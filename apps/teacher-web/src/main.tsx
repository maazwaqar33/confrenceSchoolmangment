import { useEffect, useRef, useState, type FormEvent } from 'react';
import { createRoot } from 'react-dom/client';
import './styles.css';

type Presence = 'online' | 'offline' | 'unseen';
type Device = {
    device_id: string;
    student_id: string;
    label: string;
    status: Presence;
    last_seen_at?: string;
};
type Credentials = { classroom: string; token: string };
type Snapshot = { session: string; roster: Device[]; hasNextPage: boolean };

const statusText: Record<Presence, string> = {
    online: 'Online',
    offline: 'Offline',
    unseen: 'Awaiting first check-in',
};

async function query<T>(path: string, token: string, signal: AbortSignal): Promise<T> {
    const response = await fetch(path, {
        headers: { Authorization: `Bearer ${token}` },
        redirect: 'error',
        cache: 'no-store',
        signal,
    });
    if (!response.ok) {
        if (response.status === 401) throw new Error('Sign in again with a current teacher token.');
        if (response.status === 403) throw new Error('An assigned teacher account is required.');
        if (response.status === 404) throw new Error('This classroom is unavailable or has no active session.');
        throw new Error('The classroom server could not return device status.');
    }
    return response.json() as Promise<T>;
}

function App() {
    const [classroom, setClassroom] = useState('');
    const [token, setToken] = useState('');
    const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
    const [busy, setBusy] = useState(false);
    const [message, setMessage] = useState('');
    const credentials = useRef<Credentials | null>(null);
    const request = useRef<AbortController | null>(null);

    useEffect(() => () => {
        request.current?.abort();
        request.current = null;
        credentials.current = null;
    }, []);

    function disconnect() {
        request.current?.abort();
        request.current = null;
        credentials.current = null;
        setSnapshot(null);
        setToken('');
        setMessage('');
        setBusy(false);
    }

    async function load(access: Credentials, previous?: Snapshot) {
        if (request.current) return;
        setMessage('');
        setBusy(true);
        if (!previous) setSnapshot(null);
        const controller = new AbortController();
        request.current = controller;
        const timeout = setTimeout(() => controller.abort('timeout'), 8_000);
        const root = `/api/v1/classrooms/${access.classroom}/sessions`;
        try {
            const session = previous?.session ??
                (await query<{ id: string }>(`${root}/active`, access.token, controller.signal)).id;
            if (!/^[1-9][0-9]{0,18}$/.test(session)) throw new Error('The server returned an invalid session.');
            const last = previous?.roster.at(-1);
            const after = last ? `?after=${encodeURIComponent(last.device_id)}` : '';
            const page = await query<Device[]>(`${root}/${session}/device-presence${after}`, access.token, controller.signal);
            if (request.current !== controller) return;
            setSnapshot({ session, roster: page, hasNextPage: page.length === 50 });
        } catch (error) {
            if (request.current !== controller) return;
            // Drop a previous snapshot immediately if access might have changed.
            setSnapshot(null);
            credentials.current = null;
            setMessage(controller.signal.reason === 'timeout'
                ? 'The server took too long to respond.'
                : error instanceof Error ? error.message : 'Could not connect to the classroom.');
        } finally {
            clearTimeout(timeout);
            if (request.current === controller) {
                request.current = null;
                setBusy(false);
            }
        }
    }

    function connect(event: FormEvent) {
        event.preventDefault();
        if (!window.isSecureContext) {
            setMessage('Open the teacher workspace at its trusted HTTPS address.');
            return;
        }
        const classroomID = classroom.trim();
        if (!/^[1-9][0-9]{0,18}$/.test(classroomID) || !token.trim()) {
            setMessage('Enter a classroom ID and a teacher access token.');
            return;
        }
        const access = { classroom: classroomID, token: token.trim() };
        setToken('');
        credentials.current = access;
        void load(access);
    }

    const online = snapshot?.roster.filter(device => device.status === 'online').length ?? 0;
    const connected = busy || snapshot !== null;

    return (
        <>
            <header className="topbar">
                <span>Classroom Studio</span>
                <span className="header-context">Teacher workspace</span>
            </header>
            <main className="workspace">
                <h1>Device status</h1>
                {!connected && (
                    <form className="panel connect" onSubmit={connect} aria-label="Connect to a classroom">
                        <label htmlFor="classroom">Classroom ID</label>
                        <input id="classroom" value={classroom} onChange={event => setClassroom(event.target.value)}
                            inputMode="numeric" autoComplete="off" required />
                        <label htmlFor="token">Teacher access token</label>
                        <input id="token" type="password" value={token} onChange={event => setToken(event.target.value)}
                            autoComplete="off" required />
                        <button type="submit">Load device status</button>
                    </form>
                )}
                {message && <p className="error" role="alert">{message}</p>}
                {connected && (
                    <div className="toolbar">
                        {snapshot && <p className="connection">Session {snapshot.session}</p>}
                        <div className="actions">
                            <button disabled={busy} onClick={() => {
                                if (credentials.current) void load(credentials.current);
                            }}>Refresh status</button>
                            <button className="secondary" onClick={disconnect}>Disconnect</button>
                        </div>
                    </div>
                )}
                {busy && <p role="status">Loading device status</p>}
                {snapshot && (
                    <section className="panel roster" aria-label="Enrolled classroom devices">
                        <h2>Enrolled devices</h2>
                        <p role="status">{online} online of {snapshot.roster.length} shown</p>
                        {snapshot.roster.length === 0 ? <p>No enrolled devices in this classroom.</p> : (
                            <ul className="devices">
                                {snapshot.roster.map(device => (
                                    <li key={device.device_id}>
                                        <div>
                                            <strong>{device.label}</strong>
                                            <div className="muted">Student {device.student_id}</div>
                                        </div>
                                        <div className="check-in">
                                            <span className={`badge ${device.status}`}>{statusText[device.status]}</span>
                                            {device.last_seen_at && (
                                                <time dateTime={device.last_seen_at}>
                                                    Last check-in {new Date(device.last_seen_at).toLocaleTimeString()}
                                                </time>
                                            )}
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        )}
                        {snapshot.hasNextPage && <button className="secondary" disabled={busy} onClick={() => {
                            if (credentials.current) void load(credentials.current, snapshot);
                        }}>Next page</button>}
                    </section>
                )}
            </main>
        </>
    );
}

createRoot(document.getElementById('root')!).render(<App />);
