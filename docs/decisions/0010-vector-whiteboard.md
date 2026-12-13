# Use a MySQL-backed vector event log per class session

Phase 7 must preserve shared annotations through disconnects and API restarts with bounded memory on tablets. Android Compose Canvas and browser Canvas render the same normalized points. A teacher can export those points as SVG. This uses the current Go API, MySQL and WebSocket infrastructure.

Each session has monotonic revisions. The API serializes an append with the existing class lock and commits the clear audit with the event. The authenticated actor and operation UUID identify a retry. A reconnect supplies the last confirmed revision. The server resumes there or resets to the latest clear, then sends at most 64 events per batch. Authorization is checked before streaming and again on refresh or wake-up. WebSocket credentials travel in the first frame to support browser clients without exposing bearer tokens in URLs.

Keep at most 768 visible strokes and 4,096 operations per session. The Go process holds no full board in memory. A client retains the current strokes and one unconfirmed write in memory. Only the active session is accessible through the class API. MySQL backups must include `whiteboard_events` with the classroom data. Operators should apply the institution's retention policy to historical classroom records.

Phase 7 uses the current native runtime without changes to LiveKit, Room or the PDF cache. Verify the existing 200 ms p95 synchronization target on the classroom network before release. [Architecture](../ARCHITECTURE.md#10-initial-performance-acceptance-targets)
