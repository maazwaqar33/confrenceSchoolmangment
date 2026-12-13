# Use MySQL time and one quiz receipt per student

Phase 8 uses the existing native Go service, verified HTTPS and WSS, and MySQL. The API serializes publication and submissions with classroom changes through the existing class lock. It makes the deadline decision using database time after acquiring that lock. A composite primary key protects the first accepted response and lets a lost HTTP response be recovered by repeating the same answers. Audit publication in the same transaction as the quiz.

The Android countdown is advisory and follows the server snapshot using a monotonic local clock. An assigned student receives questions and options, a deadline, and only their own receipt and score. The answer key stays on the server. Teachers can read grades and history while assigned to the classroom, including for ended sessions. Grade reads are paginated at 50 rows.

During foreground LAN interruptions, keep one queued response in memory. Backgrounding clears the token and queue. Persisting queued submissions across app restarts is deferred to the offline phase. The design adds two MySQL tables and uses the existing bounded WebSocket notifier and Android HTTP client dependency. [Controls and test steps](../PHASE-8.md)
