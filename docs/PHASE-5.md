# Phase 5 classroom documents

Teachers can upload versioned PDFs to their classroom. Assigned teachers and students can download them. Students can open cached copies in the Android lab and follow the teacher's selected page over the LAN. [Project checklist](CHECKLIST.md) · [Decision record](decisions/0006-classroom-documents.md)

## Enable documents

Use the [native Linux guide](NATIVE-LINUX.md) to install the API and MySQL on the same host. Stop the API before changing the lab schema and grants. Run the current `classroom migrate` using the schema-owner DSN, then run `provision-mysql.sh grants` with the local MySQL socket. Give the API account a private Linux directory on local storage and set `CLASSROOM_DOCUMENT_DIR` to its absolute path. Create it with mode `0700`. A systemd override can use `StateDirectory=classroom` and `Environment=CLASSROOM_DOCUMENT_DIR=/var/lib/classroom/documents`.

The API keeps document metadata, classroom grants and page state in MySQL. It stores PDF bytes in the private directory. The feature stays disabled when the document directory is unset. Keep the directory off static HTTP routes and apply the new schema and grants before serving it.

## Share and follow a PDF

The [API contract](../contracts/openapi/phase2.yaml) covers catalog pagination, upload retries, range downloads, and session page synchronization.

- Upload a PDF to the classroom with its file name, `Content-Type: application/pdf`, and an `Idempotency-Key`. Use the same key and bytes when retrying. A new upload for the same name creates another immutable version. The API limits PDFs to 20 MiB each and retains up to 200 versions or 100 MiB per classroom.
- Open the Android feasibility app and choose **Documents lab**. Enter the trusted HTTPS API address, classroom ID and current user access token. The app keeps the token in memory. A teacher can use **Upload PDF** to select a file through Android's system document picker.
- Choose **Download and open**. The app verifies the download's size and SHA-256, stores it in app-private storage, and renders it through Android's isolated PDF process. **Work offline** stops lesson updates. Use **Open PDF** from the downloaded list to reopen a version after restart.
- During an active session, the teacher opens a downloaded or shared PDF and selects **Present this page**. The student chooses **Follow lesson**. On connect and reconnect, the server sends the latest page and document version. The viewer downloads a missing version before rendering its page. Only a teacher can update the presented page.

The cache keeps up to 32 PDFs and 40 MiB on one app profile. Clear downloads before switching to another account or server. Institutional shared tablets still need their device enrollment, offline retention and release policies. An offline copy remains available until cleared. PDF header and trailer checks reject format mismatches and obvious truncation. Use institution-approved materials. [Android PDF renderer isolation](https://developer.android.com/reference/android/graphics/pdf/PdfRenderer)

## Verify the lab

Run the synthetic document smoke against the HTTPS API with its local CA. For example, from the repository root:

```bash
export PHASE2_API_ORIGIN=https://127.0.0.1:18448
export NODE_EXTRA_CA_CERTS="$PHASE2_STATE_DIR/ca.crt"
node deployment/phase5/smoke.mjs
```

The script exercises uploads, retries, two immutable versions, permission denial, byte ranges, and page snapshots. It ends the synthetic session by default. For the emulator rehearsal, set `PHASE5_EMULATOR_FIXTURE` to a new ignored file inside the private lab state. The script will keep the session open and write temporary lab credentials to that file for local testing.

Build the Android debug app with `PHASE5_API_CA_FILE` set to the lab API CA certificate and use the configured emulator. If the API certificate covers loopback, forward the API port using `adb -s emulator-5554 reverse tcp:18448 tcp:18448` and enter `https://127.0.0.1:18448` in the app. Verify the current and changed page, then switch offline and reopen a PDF after stopping and restarting the app. Retest portrait and landscape on the target tablet. The debug auto-trust resource contains only the lab CA certificate. Production clients need the institution's trusted CA.

## Back up documents

Pause uploads or stop the API during a paired backup. Back up the MySQL schema and private PDF directory together. Restore both into an isolated lab and compare the SHA-256 of each referenced PDF against the restored database. Review unreferenced files while the service is stopped before reclaiming storage. A failed or interrupted commit can leave a private unreferenced object, which the API cannot serve. See [Progress](PROGRESS.md) for completed and remaining checks.
