import { useEffect, useRef, useState } from 'react';
import type { RemoteVideoTrack, Room } from 'livekit-client';

type Selection = { path: string; token: string; label: string };
type Join = { id: string; server_url: string; token: string };

export function SelectedLiveView({ selection, close }: { selection: Selection; close: () => void }) {
    const panel = useRef<HTMLElement>(null);
    const video = useRef<HTMLVideoElement>(null);
    const [status, setStatus] = useState('Requesting live view');

    useEffect(() => {
        const life = new AbortController();
        let room: Room | undefined;
        let track: RemoteVideoTrack | undefined;
        let renew: number | undefined;
        let id: string | undefined;

        async function request(method: string) {
            return fetch(selection.path, {
                method,
                headers: {
                    Authorization: `Bearer ${selection.token}`,
                    ...(id ? { 'X-Live-View': id } : {}),
                },
                redirect: 'error',
                cache: 'no-store',
                signal: method === 'DELETE' ? AbortSignal.timeout(4_000) :
                    AbortSignal.any([life.signal, AbortSignal.timeout(5_000)]),
            });
        }

        function stop(message?: string) {
            if (life.signal.aborted) return;
            life.abort();
            window.clearTimeout(renew);
            if (track && video.current) track.detach(video.current);
            if (room) void room.disconnect().catch(() => {});
            if (id) void request('DELETE').catch(() => {});
            if (message) setStatus(message);
        }

        function scheduleRefresh() {
            if (life.signal.aborted) return;
            renew = window.setTimeout(async () => {
                try {
                    const response = await request('PUT');
                    if (response.status === 204) scheduleRefresh();
                    else stop('Live view ended');
                } catch {
                    stop('Connection lost. Live view ended');
                }
            }, 4_000);
        }

        async function open() {
            try {
                const response = await request('POST');
                if (!response.ok) throw new Error('Live view is unavailable for this device.');
                const credentials = await response.json() as Join;
                id = credentials.id;
                if (life.signal.aborted) {
                    void request('DELETE').catch(() => {});
                    return;
                }
                const endpoint = new URL(credentials.server_url);
                if (endpoint.protocol !== 'wss:' || endpoint.username || endpoint.password || endpoint.search ||
                    endpoint.hash || endpoint.pathname !== '/') throw new Error('The LiveKit address is invalid.');
                scheduleRefresh();
                const sdk = await import('livekit-client');
                if (life.signal.aborted) return;
                const connection = new sdk.Room({ adaptiveStream: true });
                room = connection;
                const subscribe = () => {
                    for (const participant of connection.remoteParticipants.values()) {
                        const publication = participant.getTrackPublication(sdk.Track.Source.ScreenShare);
                        if (publication?.kind === sdk.Track.Kind.Video) publication.setSubscribed(true);
                    }
                };
                connection.on(sdk.RoomEvent.TrackPublished, subscribe);
                connection.on(sdk.RoomEvent.TrackSubscribed, (media, publication) => {
                    if (life.signal.aborted || !video.current || publication.source !== sdk.Track.Source.ScreenShare ||
                        !(media instanceof sdk.RemoteVideoTrack)) return;
                    track?.detach(video.current);
                    track = media;
                    track.attach(video.current);
                    setStatus('Live screen');
                });
                connection.on(sdk.RoomEvent.TrackUnsubscribed, media => {
                    if (track === media && video.current) {
                        track.detach(video.current);
                        track = undefined;
                        if (!life.signal.aborted) setStatus('Waiting for the student to share');
                    }
                });
                connection.on(sdk.RoomEvent.Disconnected, () => stop('Live view ended'));
                connection.on(sdk.RoomEvent.Reconnecting, () => stop('Connection lost. Request a new live view.'));
                setStatus('Waiting for the student to share');
                await connection.connect(endpoint.origin, credentials.token, { autoSubscribe: false });
                if (life.signal.aborted) await connection.disconnect();
                else subscribe();
            } catch (error) {
                stop(error instanceof Error && error.message === 'Live view is unavailable for this device.'
                    ? error.message : 'Live view could not connect.');
            }
        }

        function visibility() {
            if (document.visibilityState !== 'visible') stop('Live view ended while the workspace was hidden.');
        }

        document.addEventListener('visibilitychange', visibility);
        panel.current?.focus();
        void open();
        return () => {
            document.removeEventListener('visibilitychange', visibility);
            stop();
        };
    }, [selection]);

    return (
        <section ref={panel} tabIndex={-1} className="panel live-view" aria-label={`Live view of ${selection.label}`}>
            <h2>{selection.label}</h2>
            <p role="status">{status}</p>
            <video ref={video} autoPlay muted playsInline hidden={status !== 'Live screen'} aria-label={`Shared screen from ${selection.label}`} />
            <button className="secondary" onClick={close}>Close live view</button>
        </section>
    );
}
