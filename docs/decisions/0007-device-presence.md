# 0007 | Session-scoped device check-ins

Use the existing device bearer and MySQL service to publish foreground connectivity. Build the teacher status view over the existing HTTPS API. One row per enrollment stores its latest session and check-in. Reads are paged and teacher-scoped, and successful reads are audited.

Each visible Android client sends one empty request roughly every 20 seconds. A 30-device class averages about 1.5 device requests per second before retries. MySQL can reuse the credential and active-session indexes, and quick retries avoid rewriting the timestamp. Teacher reads occur on explicit navigation and refresh. The feature uses the existing Go, OkHttp and React dependencies and requires no media or additional service for connectivity status.

Lab credentials are entered manually and remain in client memory while connected. Follow-up monitoring must verify Android capture consent, visible indicators, session termination, revocation and the measured cost of thumbnails and selected live viewing. Keep connectivity status independent of those capture decisions.
