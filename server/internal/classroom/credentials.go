package classroom

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory = 19 * 1024 // KiB, per operation
	argonTime   = 2
	argonLanes  = 1
	argonSalt   = 16
	argonKey    = 32
	argonHeader = "$argon2id$v=19$m=19456,t=2,p=1$"

	userPrefix   = "cs_user_"
	devicePrefix = "cs_device_"
	codePrefix   = "cs_enroll_"
)

var (
	usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)
	passwordBase64  = base64.RawStdEncoding.Strict()
	tokenBase64     = base64.RawURLEncoding.Strict()
)

func usernameValue(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func validPassword(s string) bool {
	return len(s) <= 128 && utf8.ValidString(s) && utf8.RuneCountInString(s) >= 12
}

func hashPassword(password string) string {
	salt := make([]byte, argonSalt)
	rand.Read(salt)
	sum := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonLanes, argonKey)
	return fmt.Sprintf("%s%s$%s", argonHeader, passwordBase64.EncodeToString(salt), passwordBase64.EncodeToString(sum))
}

func verifyPassword(password, encoded string) bool {
	fields, ok := strings.CutPrefix(encoded, argonHeader)
	if !ok {
		return false
	}
	saltField, hashField, ok := strings.Cut(fields, "$")
	if !ok || len(saltField) != passwordBase64.EncodedLen(argonSalt) || len(hashField) != passwordBase64.EncodedLen(argonKey) {
		return false
	}
	salt, saltErr := passwordBase64.DecodeString(saltField)
	key, keyErr := passwordBase64.DecodeString(hashField)
	if saltErr != nil || keyErr != nil || len(salt) != argonSalt || len(key) != argonKey {
		return false
	}
	candidate := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonLanes, argonKey)
	return subtle.ConstantTimeCompare(candidate, key) == 1
}

func newCredential(prefix string) (string, []byte) {
	var bytes [32]byte
	rand.Read(bytes[:])
	digest := sha256.Sum256(bytes[:])
	return prefix + tokenBase64.EncodeToString(bytes[:]), digest[:]
}

func hashCredential(token, prefix string) ([]byte, bool) {
	encoded, ok := strings.CutPrefix(token, prefix)
	if !ok || len(encoded) != tokenBase64.EncodedLen(32) {
		return nil, false
	}
	bytes, err := tokenBase64.DecodeString(encoded)
	if err != nil || len(bytes) != 32 {
		return nil, false
	}
	digest := sha256.Sum256(bytes)
	return digest[:], true
}
