import { useEffect, useRef, useState, type PointerEvent } from 'react';

const palette = { navy: '#172554', blue: '#2563eb', teal: '#0f766e', red: '#dc2626' };
type Ink = keyof typeof palette;
type Point = { x: number; y: number };
type Stroke = { id: string; kind: 'stroke'; color: Ink; points: Point[] };
type Operation = Stroke | { id: string; kind: 'clear' };
type Batch = { after: number; reset?: boolean; ready: boolean; events: (Operation & { revision: number })[] };
type Connection = 'Loading board' | 'Connected' | 'Reconnecting' | 'Classroom access ended';
const width = 1600;
const height = 1000;

function paint(canvas: HTMLCanvasElement | null, strokes: Stroke[]) {
    const ctx = canvas?.getContext('2d');
    if (!ctx) return;
    ctx.clearRect(0, 0, width, height);
    ctx.lineWidth = 5;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    for (const { color, points } of strokes) {
        const first = points[0];
        if (!first) continue;
        ctx.strokeStyle = ctx.fillStyle = palette[color];
        ctx.beginPath();
        if (points.length === 1) {
            ctx.arc(first.x, first.y, 2.5, 0, 2 * Math.PI);
            ctx.fill();
        } else {
            ctx.moveTo(first.x, first.y);
            for (const point of points.slice(1)) ctx.lineTo(point.x, point.y);
            ctx.stroke();
        }
    }
}

function exportBoard(strokes: Stroke[]) {
    const shapes = strokes.map(({ color, points }) => {
        const first = points[0];
        if (!first) return '';
        return points.length === 1
            ? `<circle cx="${first.x}" cy="${first.y}" r="2.5" fill="${palette[color]}"/>`
            : `<polyline points="${points.map(({ x, y }) => `${x},${y}`).join(' ')}" stroke="${palette[color]}"/>`;
    }).join('');
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}"><rect width="100%" height="100%" fill="white"/><g fill="none" stroke-width="5" stroke-linecap="round" stroke-linejoin="round">${shapes}</g></svg>`;
    const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = 'classroom-whiteboard.svg';
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1_000);
}

function decodeBatch(data: string, cursor: number): Batch {
    const batch: Batch = JSON.parse(data);
    if (!Number.isInteger(batch.after) || batch.after < 0 || batch.after > 4096 ||
        (!batch.reset && batch.after !== cursor) || typeof batch.ready !== 'boolean' ||
        !Array.isArray(batch.events) || batch.events.length > 64) throw new Error('Invalid batch');
    for (const [index, event] of batch.events.entries()) {
        if (event.revision !== batch.after + index + 1 || event.revision > 4096 || typeof event.id !== 'string') {
            throw new Error('Invalid revision');
        }
        if (event.kind === 'clear') continue;
        if (event.kind !== 'stroke' || !Object.hasOwn(palette, event.color) || !Array.isArray(event.points) ||
            event.points.length < 1 || event.points.length > 96 || !event.points.every(({ x, y }) =>
                Number.isInteger(x) && Number.isInteger(y) && x >= 0 && x <= width && y >= 0 && y <= height)) {
            throw new Error('Invalid stroke');
        }
    }
    return batch;
}

export default function Whiteboard({ path, token, close }: { path: string; token: string; close: () => void }) {
    const [connection, setConnection] = useState<Connection>('Loading board');
    const [color, setColor] = useState<Ink>('navy');
    const [strokes, setStrokes] = useState<Stroke[]>([]);
    const [pending, setPending] = useState<Operation | null>(null);
    const [sending, setSending] = useState(false);
    const [error, setError] = useState('');
    const main = useRef<HTMLCanvasElement>(null);
    const preview = useRef<HTMLCanvasElement>(null);
    const title = useRef<HTMLHeadingElement>(null);
    const transport = useRef<WebSocket | null>(null);
    const draft = useRef<{ pointer: number; stroke: Stroke } | null>(null);
    const request = useRef<AbortController | null>(null);
    const accessEnded = useRef(false);

    useEffect(() => title.current?.focus(), []);

    useEffect(() => {
        let cursor = 0;
        let board: Stroke[] = [];
        let socket: WebSocket;
        let retry: number;
        let delay = 500;
        let stopped = false;
        const endpoint = new URL(`${path}/events`, window.location.href);
        endpoint.protocol = endpoint.protocol === 'https:' ? 'wss:' : 'ws:';

        function connect() {
            socket = new WebSocket(endpoint);
            transport.current = socket;
            socket.onopen = () => socket.send(JSON.stringify({ token, after: cursor }));
            socket.onmessage = message => {
                if (stopped || accessEnded.current) return;
                try {
                    const batch = decodeBatch(message.data as string, cursor);
                    if (batch.reset || batch.events.length) {
                        const next = batch.reset ? [] : [...board];
                        for (const event of batch.events) {
                            if (event.kind === 'clear') next.length = 0;
                            else next.push(event);
                        }
                        board = next;
                        setStrokes(board);
                    }
                    cursor = batch.after + batch.events.length;
                    setPending(current => current && batch.events.some(event => event.id === current.id) ? null : current);
                    if (batch.ready) {
                        delay = 500;
                        setConnection('Connected');
                    }
                } catch {
                    socket.close();
                }
            };
            socket.onclose = event => {
                if (stopped || accessEnded.current) return;
                draft.current = null;
                if (event.code === 1008) {
                    accessEnded.current = true;
                    request.current?.abort();
                    paint(preview.current, []);
                    setStrokes([]);
                    setPending(null);
                    setConnection('Classroom access ended');
                    return;
                }
                paint(preview.current, []);
                setConnection('Reconnecting');
                retry = window.setTimeout(connect, delay);
                delay = Math.min(8_000, delay * 2);
            };
        }

        connect();
        return () => {
            stopped = true;
            window.clearTimeout(retry);
            socket.close();
            transport.current = null;
            request.current?.abort();
            request.current = null;
        };
    }, [path, token]);

    useEffect(() => paint(main.current, strokes), [strokes]);

    async function send(operation: Operation) {
        if (connection !== 'Connected' || request.current) return;
        const controller = new AbortController();
        request.current = controller;
        setPending(operation);
        setSending(true);
        setError('');
        try {
            const response = await fetch(`${path}/operations`, {
                method: 'POST', redirect: 'error',
                headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
                signal: AbortSignal.any([controller.signal, AbortSignal.timeout(6_000)]),
                body: JSON.stringify(operation),
            });
            if (controller.signal.aborted) return;
            if (response.ok) {
                setPending(null);
            } else if ([401, 403, 404].includes(response.status)) {
                accessEnded.current = true;
                transport.current?.close();
                setStrokes([]);
                setPending(null);
                setConnection('Classroom access ended');
            } else if (response.status === 409) {
                setPending(null);
                setError('The board rejected the operation. Clear the board if it has reached its stroke limit.');
            } else {
                setError('The change was not confirmed. Retry to send it again.');
            }
        } catch {
            if (!controller.signal.aborted) setError('The change was not confirmed. Retry to send it again.');
        } finally {
            if (request.current === controller) {
                request.current = null;
                setSending(false);
            }
        }
    }

    function point(event: PointerEvent<HTMLCanvasElement>): Point {
        const rect = event.currentTarget.getBoundingClientRect();
        return {
            x: Math.min(width, Math.max(0, Math.round((event.clientX - rect.left) * width / rect.width))),
            y: Math.min(height, Math.max(0, Math.round((event.clientY - rect.top) * height / rect.height))),
        };
    }

    function move(event: PointerEvent<HTMLCanvasElement>) {
        const current = draft.current;
        if (current?.pointer !== event.pointerId) return;
        const points = current.stroke.points;
        const next = point(event);
        const last = points.at(-1);
        if (last?.x === next.x && last.y === next.y) return;
        if (points.length === 96) {
            const reduced = points.filter((_, index) => index % 2 === 0);
            current.stroke.points = [...reduced, next];
        } else points.push(next);
        paint(preview.current, [current.stroke]);
    }

    function finish(event: PointerEvent<HTMLCanvasElement>, save: boolean) {
        if (draft.current?.pointer !== event.pointerId) return;
        if (save) move(event);
        const operation = draft.current.stroke;
        draft.current = null;
        paint(preview.current, []);
        if (save) void send(operation);
    }

    const canDraw = connection === 'Connected' && !sending && pending === null;
    return (
        <section className="panel whiteboard" aria-label="Classroom whiteboard">
            <div className="toolbar">
                <h2 ref={title} tabIndex={-1}>Whiteboard</h2>
                <button className="secondary" onClick={close}>Back to devices</button>
            </div>
            <p role="status">{connection}{connection === 'Connected' && !strokes.length ? ' · Board is empty' : ''}</p>
            {error && <p className="error" role="alert">{error}</p>}
            <div className="actions" aria-label="Whiteboard controls">
                {(Object.keys(palette) as Ink[]).map(ink => <button key={ink} className="secondary ink"
                    aria-pressed={color === ink} disabled={!canDraw} onClick={() => setColor(ink)}>
                    <span className="ink-swatch" style={{ backgroundColor: palette[ink] }} />{ink}
                </button>)}
                <button className="secondary" disabled={!canDraw || !strokes.length} onClick={() => {
                    if (window.confirm('Clear the shared whiteboard for this class?')) {
                        void send({ id: crypto.randomUUID(), kind: 'clear' });
                    }
                }}>Clear board</button>
                <button className="secondary" disabled={connection !== 'Connected' || !strokes.length}
                    onClick={() => exportBoard(strokes)}>Export SVG</button>
                {pending && !sending && <>
                    <button disabled={connection !== 'Connected'} onClick={() => void send(pending)}>Retry change</button>
                    <button className="secondary" onClick={() => { setPending(null); setError(''); }}>Dismiss retry</button>
                </>}
            </div>
            <div className="board-surface">
                <canvas width={width} height={height} ref={main} aria-hidden="true" />
                <canvas width={width} height={height} ref={preview} aria-label="Draw on the shared whiteboard"
                    onPointerDown={event => {
                        if (!canDraw || draft.current || !event.isPrimary || event.button !== 0) return;
                        event.currentTarget.setPointerCapture(event.pointerId);
                        const stroke: Stroke = { id: crypto.randomUUID(), kind: 'stroke', color, points: [point(event)] };
                        draft.current = { pointer: event.pointerId, stroke };
                        paint(preview.current, [stroke]);
                    }} onPointerMove={move} onPointerUp={event => finish(event, true)}
                    onPointerCancel={event => finish(event, false)} onLostPointerCapture={event => finish(event, false)} />
            </div>
        </section>
    );
}
