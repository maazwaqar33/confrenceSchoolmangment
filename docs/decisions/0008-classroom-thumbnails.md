# 0008 | Consent-based classroom thumbnails

Use Android MediaProjection with its system consent dialog and a visible foreground service. The student starts sharing and can stop from the app, foreground notification or Android capture controls. Android requests one 320×180 frame roughly every five seconds and detaches its virtual-display surface between samples. JPEGs are limited to 15 KiB and travel over the trusted local HTTPS API.

Each sharing session gets a short-lived lease bound to the active classroom session and enrolled device. The Go process retains only the latest preview for up to 15 seconds. Lease replacement, explicit stop, class end and device revocation discard the corresponding preview. A failed upload stops the Android service. Role and enrollment checks run on every update and teacher read. Teachers opt in to a refreshed preview list and successful reads are audited. The browser clears images when the class is inaccessible, the tab is hidden or the teacher disconnects.

The store is bounded at 256 concurrent leases, with up to 3.75 MiB of JPEG data per Go process. At the size ceiling, 30 devices publishing every five seconds send up to 0.74 Mbps of JPEG payload in aggregate. The teacher’s base64 response has its own bandwidth cost. The lab requires one Go process to keep the transient previews available. It adds no database storage, media encoding server or runtime dependency.

Selected continuous live viewing still requires its own consent and a LiveKit access lifecycle. The live implementation must close active access and reject rejoin when the class ends or authorization changes. Test this against a self-hosted SFU before enabling live monitoring in a classroom.
