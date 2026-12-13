import { useEffect, useRef, useState, type FormEvent } from 'react';
import { createRoot } from 'react-dom/client';
import type { RemoteTrackPublication, RemoteVideoTrack, Room } from 'livekit-client';
import './styles.css';

type Status = 'ready' | 'connecting' | 'waiting' | 'projecting' | 'reconnecting' | 'offline' | 'error';

const labels: Record<Status, string> = {
    ready: 'Ready to connect',
    connecting: 'Connecting',
    waiting: 'Waiting for the teacher',
    projecting: 'Presentation live',
    reconnecting: 'Reconnecting',
    offline: 'Connection ended',
    error: 'Could not connect',
};

const instructions: Record<Status, string> = {
    ready: 'Enter the local media address and display token to join a classroom.',
    connecting: 'Checking the local connection and display permission.',
    waiting: 'The presentation will appear when the teacher starts sharing.',
    projecting: '',
    reconnecting: 'The presentation will resume when the connection returns.',
    offline: 'Enter a current display token to reconnect.',
    error: 'Check the local address, trusted certificate, and display token.',
};

function secureOrigin(value: string): string | undefined {
    try {
        const url = new URL(value.trim());
        if (url.protocol === 'wss:' && url.hostname && !url.username && !url.password &&
            !url.search && !url.hash && (url.pathname === '/' || url.pathname === '')) {
            return url.origin;
        }
    } catch {
        return undefined;
    }
    return undefined;
}

function Projector() {
    const roomRef = useRef<Room | null>(null);
    const pending = useRef<AbortController | null>(null);
    const video = useRef<HTMLVideoElement>(null);
    const stage = useRef<HTMLElement>(null);
    const attachedTrack = useRef<RemoteVideoTrack | undefined>(undefined);
    const [address, setAddress] = useState('');
    const [token, setToken] = useState('');
    const [status, setStatus] = useState<Status>('ready');
    const [formError, setFormError] = useState('');
    const connected = status === 'waiting' || status === 'projecting' || status === 'reconnecting';
    const connecting = status === 'connecting';

    function showTrack(track?: RemoteVideoTrack) {
        if (!video.current || attachedTrack.current === track) return;
        attachedTrack.current?.detach(video.current);
        attachedTrack.current = track;
        track?.attach(video.current);
    }

    function disconnect(next: Status) {
        pending.current?.abort();
        pending.current = null;
        const room = roomRef.current;
        roomRef.current = null;
        showTrack();
        if (room) void room.disconnect().catch(() => {});
        setStatus(next);
    }

    useEffect(() => () => {
        pending.current?.abort();
        const room = roomRef.current;
        roomRef.current = null;
        if (room) void room.disconnect().catch(() => {});
    }, []);

    async function connect(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (pending.current || roomRef.current) return;
        if (!window.isSecureContext) {
            setFormError('Open the projector over trusted HTTPS.');
            return;
        }
        const url = secureOrigin(address);
        if (!url || !token.trim()) {
            setFormError('Enter a WSS origin and a current display token.');
            return;
        }
        setFormError('');
        setToken('');
        setStatus('connecting');
        const attempt = new AbortController();
        pending.current = attempt;
        const sdk = await import('livekit-client').catch(() => undefined);
        if (attempt.signal.aborted) return;
        if (!sdk) {
            disconnect('error');
            return;
        }
        pending.current = null;
        const { Room, RemoteVideoTrack, RoomEvent, Track } = sdk;
        const room = new Room({ adaptiveStream: true });
        roomRef.current = room;
        let selected: RemoteTrackPublication | undefined;
        // Reconnect can announce tracks before the SFU has restored its permissions.
        let ready = false;
        let joined = false;

        function refreshVideo() {
            if (roomRef.current !== room || !ready || !video.current) return;
            const track = selected?.videoTrack;
            if (track instanceof RemoteVideoTrack && !selected?.isMuted) {
                showTrack(track);
                setStatus('projecting');
            } else {
                showTrack();
                setStatus('waiting');
            }
        }

        function selectPresentation(removed?: RemoteTrackPublication) {
            if (roomRef.current !== room || !ready || selected) return;
            for (const participant of room.remoteParticipants.values()) {
                const publication = participant.getTrackPublication(Track.Source.ScreenShare);
                if (publication?.kind === Track.Kind.Video && publication !== removed) {
                    selected = publication;
                    if (!publication.isSubscribed) publication.setSubscribed(true);
                    refreshVideo();
                    return;
                }
            }
            refreshVideo();
        }

        room
            .on(RoomEvent.TrackPublished, () => selectPresentation())
            .on(RoomEvent.TrackSubscribed, refreshVideo)
            .on(RoomEvent.TrackUnsubscribed, (_track, publication) => {
                if (roomRef.current === room && ready && selected === publication) {
                    showTrack();
                    setStatus('waiting');
                }
            })
            .on(RoomEvent.TrackMuted, refreshVideo)
            .on(RoomEvent.TrackUnmuted, refreshVideo)
            .on(RoomEvent.TrackUnpublished, (publication) => {
                if (selected === publication) {
                    selected = undefined;
                    selectPresentation(publication);
                }
            })
            .on(RoomEvent.Reconnecting, () => {
                if (roomRef.current !== room) return;
                ready = false;
                showTrack();
                setStatus('reconnecting');
            })
            .on(RoomEvent.Reconnected, () => {
                if (roomRef.current !== room) return;
                ready = true;
                selected = undefined;
                selectPresentation();
            })
            .on(RoomEvent.Disconnected, () => {
                if (roomRef.current === room) disconnect(joined ? 'offline' : 'error');
            });

        try {
            await room.connect(url, token.trim(), { autoSubscribe: false, maxRetries: 0 });
            if (roomRef.current !== room) return;
            const permissions = room.localParticipant.permissions;
            if (!permissions?.canSubscribe || permissions.canPublish || permissions.canPublishData) {
                disconnect('error');
                setFormError('This token does not have display-only permission.');
                return;
            }
            ready = true;
            joined = true;
            selectPresentation();
        } catch {
            if (roomRef.current === room) disconnect('error');
        }
    }

    return (
        <>
            <header className="topbar">
                <div className="brand">Classroom Studio</div>
                <span className="topbar-label">Projector</span>
            </header>
            <main className="workspace">
                <section className="settings" aria-labelledby="projector-heading">
                    <h1 id="projector-heading">Classroom projector</h1>
                    <form onSubmit={(event) => void connect(event)} hidden={connected}>
                        <label htmlFor="media-address">Local media address</label>
                        <input id="media-address" type="url" value={address} onChange={(event) => setAddress(event.target.value)}
                            placeholder="wss://classroom.local" autoComplete="off" spellCheck={false} disabled={connecting} required />
                        <label htmlFor="display-token">Display token</label>
                        <input id="display-token" type="password" value={token} onChange={(event) => setToken(event.target.value)}
                            autoComplete="off" spellCheck={false} disabled={connecting} required />
                        {formError && <p className="form-error" role="alert">{formError}</p>}
                        <button type="submit" disabled={connecting}>{connecting ? 'Connecting...' : 'Connect display'}</button>
                    </form>
                    {connected && (
                        <div className="stage-controls">
                            {status === 'projecting' && document.fullscreenEnabled && (
                                <button type="button" onClick={() => {
                                    void stage.current?.requestFullscreen().catch(() => setFormError('Full screen is unavailable.'));
                                }}>Full screen</button>
                            )}
                            <button className="secondary" type="button" onClick={() => disconnect('ready')}>Disconnect display</button>
                            {formError && <p className="form-error" role="alert">{formError}</p>}
                        </div>
                    )}
                </section>
                <section className="stage" ref={stage} aria-label="Presentation" data-state={status}>
                    <video ref={video} aria-label="Shared screen" autoPlay playsInline muted hidden={status !== 'projecting'} />
                    <div className="stage-message" role="status" aria-live="polite">
                        <p className="status-title">{labels[status]}</p>
                        {instructions[status] && <p>{instructions[status]}</p>}
                    </div>
                </section>
            </main>
        </>
    );
}

createRoot(document.getElementById('root')!).render(<Projector />);
