package classroom

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	documentMaxSize      = 20 << 20
	documentClassQuota   = 100 << 20
	documentVersionQuota = 200
)

var (
	errPDF           = errors.New("expected application/pdf with a valid PDF header and trailer")
	errDocumentQuota = errors.New("classroom document storage quota reached")
	objectKeyPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
	uploadKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	pdfHeaderPattern = regexp.MustCompile(`^%PDF-(1\.[0-7]|2\.0)(\r|\n)`)
)

type Documents struct {
	root          *os.Root
	uploads       chan struct{}
	done          chan struct{}
	mu            sync.Mutex
	followers     map[documentSession]map[chan struct{}]struct{}
	followerCount int
}

type DocumentVersion struct {
	ID        int64     `json:"id,string"`
	Name      string    `json:"name"`
	Version   int       `json:"version"`
	Size      int64     `json:"size"`
	Digest    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
}

const documentColumns = "id, name, version, byte_size, sha256, created_at"

func (v *DocumentVersion) destinations() []any {
	return []any{&v.ID, &v.Name, &v.Version, &v.Size, &v.Digest, &v.CreatedAt}
}

func OpenDocuments(path string) (*Documents, error) {
	if path == "" {
		return nil, nil
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New("CLASSROOM_DOCUMENT_DIR must be an absolute private directory")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, errors.New("could not create the document directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, errors.New("could not open the document directory")
	}
	info, err := root.Stat(".")
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		root.Close()
		return nil, errors.New("document storage must be private to the service account")
	}
	return &Documents{
		root: root, uploads: make(chan struct{}, 4), done: make(chan struct{}),
		followers: make(map[documentSession]map[chan struct{}]struct{}),
	}, nil
}

func (d *Documents) Close() error {
	close(d.done)
	return d.root.Close()
}

func (s *Store) DocumentsReady(ctx context.Context) error {
	var ok bool
	return s.db.QueryRowContext(ctx, `SELECT TRUE FROM schema_migrations WHERE name = 'migrations/002_documents.sql'`).Scan(&ok)
}

func validDocumentName(raw string) (string, bool) {
	name, ok := labelValue(raw, 120)
	return name, ok && utf8.ValidString(name) && !strings.HasPrefix(name, ".") &&
		!strings.ContainsAny(name, `/\`) && strings.HasSuffix(strings.ToLower(name), ".pdf")
}

func checkDocumentClass(ctx context.Context, db rowQueryer, classroomID int64, actor Account) error {
	var id int64
	err := db.QueryRowContext(ctx, `SELECT m.classroom_id FROM classroom_members m
		JOIN accounts a ON a.id = m.account_id
		WHERE m.classroom_id = ? AND a.id = ? AND a.role = ? AND a.disabled_at IS NULL`,
		classroomID, actor.ID, actor.Role).Scan(&id)
	return mapNoRows(err, errNotFound)
}

func (a *api) documentAccess(r *http.Request, actor Account) (int64, error) {
	if actor.Role != Teacher && actor.Role != Student {
		return 0, errForbidden
	}
	id, err := routeID(r, "classroomID")
	if err != nil {
		return 0, err
	}
	if a.documents == nil {
		return 0, errBusy
	}
	return id, checkDocumentClass(r.Context(), a.store.db, id, actor)
}

func (a *api) listDocuments(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := a.documentAccess(r, actor)
	if err != nil {
		return err
	}
	after, err := afterID(r)
	if err != nil {
		return err
	}
	rows, err := a.store.db.QueryContext(r.Context(), `SELECT `+documentColumns+` FROM document_versions
		WHERE classroom_id = ? AND id > ? ORDER BY id LIMIT 50`, classroomID, after)
	if err != nil {
		return err
	}
	defer rows.Close()
	versions := make([]DocumentVersion, 0, 50)
	for rows.Next() {
		var v DocumentVersion
		if err := rows.Scan(v.destinations()...); err != nil {
			return err
		}
		versions = append(versions, v)
	}
	return reply(w, http.StatusOK, versions, rows.Err())
}

func (a *api) uploadDocument(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := a.documentAccess(r, actor)
	if err != nil {
		return err
	}
	name, ok := validDocumentName(r.URL.Query().Get("name"))
	requestKey := r.Header.Get("Idempotency-Key")
	if !ok || !uploadKeyPattern.MatchString(requestKey) {
		return errInvalid
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/pdf" {
		return errPDF
	}
	if r.ContentLength > documentMaxSize {
		return errBodySize
	}
	select {
	case a.documents.uploads <- struct{}{}:
		defer func() { <-a.documents.uploads }()
	default:
		return errBusy
	}

	blob, err := a.documents.stage(http.MaxBytesReader(w, r.Body, documentMaxSize))
	if err != nil {
		return err
	}
	retain := false
	defer func() {
		if !retain {
			if err := a.documents.root.Remove(blob.key); err != nil {
				a.logger.Warn("could not remove an uncommitted document file")
			}
		}
	}()
	ctx := r.Context()
	status := http.StatusCreated
	v := DocumentVersion{Name: name, Size: blob.size, Digest: blob.digest}
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkDocumentClass(ctx, tx, classroomID, actor); err != nil {
			return err
		}
		var previous DocumentVersion
		err := tx.QueryRowContext(ctx, "SELECT "+documentColumns+` FROM document_versions
			WHERE classroom_id = ? AND issued_by = ? AND upload_key = ?`, classroomID, actor.ID, requestKey).
			Scan(previous.destinations()...)
		if err == nil {
			if previous.Name != name || previous.Digest != blob.digest || previous.Size != blob.size {
				return errConflict
			}
			v, status = previous, http.StatusOK
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var count int
		var size int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(byte_size), 0) FROM document_versions WHERE classroom_id = ?`,
			classroomID).Scan(&count, &size); err != nil {
			return err
		}
		if count >= documentVersionQuota || size+v.Size > documentClassQuota {
			return errDocumentQuota
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM document_versions WHERE classroom_id = ? AND name = ?`,
			classroomID, name).Scan(&v.Version); err != nil {
			return err
		}
		v.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
		v.ID, err = insertID(ctx, tx, `INSERT INTO document_versions
			(classroom_id, issued_by, name, version, byte_size, sha256, object_key, upload_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, classroomID, actor.ID, name, v.Version, v.Size, v.Digest, blob.key, requestKey, v.CreatedAt)
		if err != nil {
			return err
		}
		if err := audit(ctx, tx, actor.ID, "document.upload", v.ID, classroomID); err != nil {
			return err
		}
		// Preserve the synced object if the database connection fails at commit:
		// the server might already have committed.
		retain = true
		return nil
	})
	return reply(w, status, v, err)
}

type documentBlob struct {
	key, digest string
	size        int64
}

func (d *Documents) stage(body io.Reader) (documentBlob, error) {
	var random [16]byte
	rand.Read(random[:])
	blob := documentBlob{key: hex.EncodeToString(random[:])}
	file, err := d.root.OpenFile(blob.key, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return blob, err
	}
	ready := false
	defer func() {
		file.Close()
		if !ready {
			_ = d.root.Remove(blob.key)
		}
	}()
	hash := sha256.New()
	blob.size, err = io.Copy(io.MultiWriter(file, hash), body)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return blob, errBodySize
		}
		return blob, err
	}
	var header [10]byte
	if _, err := file.ReadAt(header[:], 0); err != nil || !pdfHeaderPattern.Match(header[:]) {
		return blob, errPDF
	}
	// Reject truncated uploads and obvious format mismatches without parsing active PDF content.
	tail := make([]byte, min(blob.size, 2048))
	if _, err := file.ReadAt(tail, blob.size-int64(len(tail))); err != nil ||
		!bytes.HasSuffix(bytes.TrimRight(tail, " \r\n\t\f"), []byte("%%EOF")) ||
		!bytes.Contains(tail, []byte("startxref")) {
		return blob, errPDF
	}
	if err := file.Sync(); err != nil {
		return blob, err
	}
	if err := file.Close(); err != nil {
		return blob, err
	}
	if runtime.GOOS != "windows" {
		dir, err := d.root.Open(".")
		if err != nil {
			return blob, err
		}
		err = dir.Sync()
		dir.Close()
		if err != nil {
			return blob, err
		}
	}
	blob.digest = hex.EncodeToString(hash.Sum(nil))
	ready = true
	return blob, nil
}

func (a *api) downloadDocument(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := a.documentAccess(r, actor)
	if err != nil {
		return err
	}
	id, err := routeID(r, "documentID")
	if err != nil {
		return err
	}
	var v DocumentVersion
	var key string
	if err := a.store.db.QueryRowContext(r.Context(), "SELECT "+documentColumns+`, object_key
		FROM document_versions WHERE classroom_id = ? AND id = ?`, classroomID, id).
		Scan(append(v.destinations(), &key)...); err != nil {
		return mapNoRows(err, errNotFound)
	}
	if !objectKeyPattern.MatchString(key) {
		return errors.New("invalid document storage reference")
	}
	file, err := a.documents.root.Open(key)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != v.Size {
		return errors.New("document file does not match its metadata")
	}
	if strings.Contains(r.Header.Get("Range"), ",") {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", v.Size))
		return reply(w, http.StatusRequestedRangeNotSatisfiable, map[string]string{"error": "request one byte range"}, nil)
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": v.Name}))
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("ETag", `"`+v.Digest+`"`)
	http.ServeContent(w, r, v.Name, v.CreatedAt, file)
	return nil
}
