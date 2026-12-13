import { lazy, Suspense, useEffect, useRef, useState, type FormEvent } from 'react';
import { createRoot } from 'react-dom/client';
import { SelectedLiveView } from './SelectedLiveView';
import './styles.css';

const Whiteboard = lazy(() => import('./Whiteboard'));
const Quizzes = lazy(() => import('./Quizzes'));

type Presence = 'online' | 'offline' | 'unseen';
type Device = {
    device_id: string;
    student_id: string;
    label: string;
    status: Presence;
    last_seen_at?: string;
    thumbnail_jpeg?: string;
    live_view_available?: boolean;
};
type Credentials = { classroom: string; token: string };
type PageLocation = { session: string; after?: string };
type Snapshot = PageLocation & { roster: Device[]; hasNextPage: boolean };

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
    const [previews, setPreviews] = useState(false);
    const [liveView, setLiveView] = useState<{ path: string; token: string; label: string } | null>(null);
    const [tool, setTool] = useState<{ kind: 'whiteboard' | 'quiz'; path: string; token: string } | null>(null);
    const credentials = useRef<Credentials | null>(null);
    const request = useRef<AbortController | null>(null);
    const liveTrigger = useRef<HTMLButtonElement | null>(null);
    const toolTrigger = useRef<HTMLButtonElement | null>(null);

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
        setPreviews(false);
        setLiveView(null);
        setTool(null);
        setToken('');
        setMessage('');
        setBusy(false);
    }

    async function load(access: Credentials, location?: PageLocation, showPreviews = false) {
        if (request.current) return;
        setMessage('');
        setBusy(true);
        if (!location) setSnapshot(null);
        const controller = new AbortController();
        request.current = controller;
        const timeout = setTimeout(() => controller.abort('timeout'), 8_000);
        const root = `/api/v1/classrooms/${access.classroom}/sessions`;
        try {
            const session = location?.session ??
                (await query<{ id: string }>(`${root}/active`, access.token, controller.signal)).id;
            if (!/^[1-9][0-9]{0,18}$/.test(session)) throw new Error('The server returned an invalid session.');
            const parameters = new URLSearchParams();
            if (location?.after) parameters.set('after', location.after);
            if (showPreviews) parameters.set('previews', 'true');
            const suffix = parameters.size ? `?${parameters}` : '';
            const page = await query<Device[]>(`${root}/${session}/device-presence${suffix}`, access.token, controller.signal);
            if (request.current !== controller) return;
            setSnapshot({ session, after: location?.after, roster: page, hasNextPage: page.length === 50 });
        } catch (error) {
            if (request.current !== controller) return;
            // Drop a previous snapshot immediately if access might have changed.
            setSnapshot(null);
            setPreviews(false);
            setLiveView(null);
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

    useEffect(() => {
        if (!previews) return;
        function hideWhenAway() {
            if (document.visibilityState === 'visible') return;
            request.current?.abort();
            request.current = null;
            setBusy(false);
            setPreviews(false);
            setLiveView(null);
            setSnapshot(current => current && {
                ...current, roster: current.roster.map(device => ({ ...device, thumbnail_jpeg: undefined })),
            });
        }
        const timer = window.setTimeout(() => {
            if (snapshot && credentials.current && document.visibilityState === 'visible') {
                void load(credentials.current, snapshot, true);
            }
        }, 5_000);
        document.addEventListener('visibilitychange', hideWhenAway);
        return () => {
            window.clearTimeout(timer);
            document.removeEventListener('visibilitychange', hideWhenAway);
        };
    }, [previews, snapshot]);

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
    const sharing = previews ? snapshot?.roster.filter(device => device.thumbnail_jpeg).length ?? 0 : 0;
    const connected = busy || snapshot !== null;
    function requestLiveView(device: Device, trigger: HTMLButtonElement) {
        const current = credentials.current;
        if (!current || !snapshot) return;
        liveTrigger.current = trigger;
        setLiveView({ label: device.label, token: current.token,
            path: `/api/v1/classrooms/${current.classroom}/sessions/${snapshot.session}/live-view/${device.device_id}` });
    }

    function closeLiveView() {
        setLiveView(null);
        window.requestAnimationFrame(() => liveTrigger.current?.focus());
    }

    function openTool(kind: 'whiteboard' | 'quiz', trigger: HTMLButtonElement) {
        const current = credentials.current;
        if (!current || !snapshot) return;
        setLiveView(null);
        setPreviews(false);
        setSnapshot({ ...snapshot, roster: snapshot.roster.map(device => ({ ...device, thumbnail_jpeg: undefined })) });
        toolTrigger.current = trigger;
        setTool({ kind, token: current.token,
            path: `/api/v1/classrooms/${current.classroom}/sessions/${snapshot.session}/${kind}` });
    }

    function closeTool() {
        setTool(null);
        window.requestAnimationFrame(() => {
            const previous = toolTrigger.current;
            if (previous) document.getElementById(previous.id)?.focus();
        });
    }

    return (
        <>
            <header className="topbar">
                <span>Classroom Studio</span>
                <span className="header-context">Teacher workspace</span>
            </header>
            <main className="workspace">
                <h1>{tool ? 'Classroom tools' : 'Device status'}</h1>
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
                            {!tool && <button disabled={busy} onClick={() => {
                                if (credentials.current) void load(credentials.current, undefined, previews);
                            }}>Refresh status</button>}
                            {snapshot && !tool && <button id="open-whiteboard" disabled={busy}
                                onClick={event => openTool('whiteboard', event.currentTarget)}>Open whiteboard</button>}
                            {snapshot && !tool && <button id="open-quizzes" disabled={busy}
                                onClick={event => openTool('quiz', event.currentTarget)}>Open quizzes</button>}
                            {snapshot && !tool && <button className="secondary" disabled={busy} aria-pressed={previews} onClick={() => {
                                if (!credentials.current) return;
                                setPreviews(!previews);
                                void load(credentials.current, snapshot, !previews);
                            }}>{previews ? 'Hide thumbnails' : 'Show thumbnails'}</button>}
                            <button className="secondary" onClick={disconnect}>Disconnect</button>
                        </div>
                    </div>
                )}
                {busy && <p role="status">Loading device status</p>}
                {liveView && <SelectedLiveView selection={liveView} close={closeLiveView} />}
                {tool && <Suspense fallback={<p role="status">Loading classroom tool</p>}>
                    {tool.kind === 'whiteboard' ? <Whiteboard {...tool} close={closeTool} /> : <Quizzes {...tool} close={closeTool} />}
                </Suspense>}
                {snapshot && !tool && (
                    <section className="panel roster" aria-label="Enrolled classroom devices">
                        <h2>Enrolled devices</h2>
                        <p role="status">{previews ? `${sharing} of ${snapshot.roster.length} sharing previews` :
                            `${online} online of ${snapshot.roster.length} shown`}</p>
                        {snapshot.roster.length === 0 ? <p>No enrolled devices in this classroom.</p> : (
                            <ul className={previews ? 'devices preview-grid' : 'devices'}>
                                {snapshot.roster.map(device => (
                                    <li key={device.device_id}>
                                        <div>
                                            <strong>{device.label}</strong>
                                            <div className="muted">Student {device.student_id}</div>
                                            {previews && (device.thumbnail_jpeg ? (
                                                device.live_view_available ? (
                                                    <button className="preview-select" disabled={liveView !== null}
                                                        aria-label={`Request live view of ${device.label}`} onClick={event => requestLiveView(device, event.currentTarget)}>
                                                        <img className="thumbnail" src={`data:image/jpeg;base64,${device.thumbnail_jpeg}`}
                                                            width={320} height={180} alt={`Shared screen preview from ${device.label}`} />
                                                    </button>
                                                ) : <img className="thumbnail" src={`data:image/jpeg;base64,${device.thumbnail_jpeg}`}
                                                    width={320} height={180} alt={`Shared screen preview from ${device.label}`} />
                                            ) : <div className="preview-empty muted">No preview shared</div>)}
                                        </div>
                                        <div className="check-in">
                                            <span className={`badge ${device.status}`}>
                                                {previews && device.thumbnail_jpeg ? 'Sharing preview' : statusText[device.status]}
                                            </span>
                                            {device.last_seen_at && (
                                                <time dateTime={device.last_seen_at}>
                                                    Last check-in {new Date(device.last_seen_at).toLocaleTimeString()}
                                                </time>
                                            )}
                                            {device.live_view_available && (!previews || !device.thumbnail_jpeg) && (
                                                <button className="secondary" disabled={liveView !== null}
                                                    aria-label={`Request live view of ${device.label}`} onClick={event => requestLiveView(device, event.currentTarget)}>
                                                    Request live view
                                                </button>
                                            )}
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        )}
                        {snapshot.hasNextPage && <button className="secondary" disabled={busy} onClick={() => {
                            if (credentials.current) void load(credentials.current, {
                                session: snapshot.session, after: snapshot.roster.at(-1)?.device_id,
                            }, previews);
                        }}>Next page</button>}
                    </section>
                )}
            </main>
        </>
    );
}

createRoot(document.getElementById('root')!).render(<App />);
