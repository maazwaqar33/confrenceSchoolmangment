import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const state = resolve(process.env.PHASE2_STATE_DIR ?? 'deployment/native-linux/lab-state');
const origin = new URL(process.env.PHASE2_API_ORIGIN ?? 'https://127.0.0.1:8444');
assert.equal(origin.protocol, 'https:');
const fixtureFile = process.env.PHASE6_CLIENT_FIXTURE;
assert.ok(fixtureFile, 'Set PHASE6_CLIENT_FIXTURE to a fresh disposable classroom fixture.');
const fixture = JSON.parse(readFileSync(fixtureFile, 'utf8'));
const root = `/api/v1/classrooms/${fixture.classroom}/sessions/${fixture.session}`;
const publisher = '/api/v1/device/live-view';

async function api(method, route, token, expected, id, body) {
    const response = await fetch(new URL(route, origin), {
        method, signal: AbortSignal.timeout(8_000), redirect: 'error',
        headers: {
            ...(token && { Authorization: `Bearer ${token}` }),
            ...(id && { 'X-Live-View': id }),
            ...(body && { 'Content-Type': 'application/json' }),
        },
        body: body ? JSON.stringify(body) : undefined,
    });
    assert.equal(response.status, expected, `${method} ${route}`);
    if (response.ok && response.status !== 204) return response.json();
    await response.arrayBuffer();
}

function signalSocket({ server_url, token }) {
    const url = new URL('/rtc', server_url);
    assert.equal(url.protocol, 'wss:');
    url.search = new URLSearchParams({ access_token: token, protocol: '16', sdk: 'js', auto_subscribe: '0' }).toString();
    return new WebSocket(url);
}

function waitEvent(socket, event, timeout = 8_000) {
    return new Promise((resolve, reject) => {
        const deadline = setTimeout(() => reject(new Error(`LiveKit socket did not report ${event}`)), timeout);
        socket.addEventListener(event, () => { clearTimeout(deadline); resolve(); }, { once: true });
        if (event === 'open') socket.addEventListener('error', () => {
            clearTimeout(deadline);
            reject(new Error('LiveKit refused a newly authorized connection'));
        }, { once: true });
    });
}

async function cannotRejoin({ server_url, token }) {
    const url = new URL('/rtc/validate', server_url);
    url.protocol = 'https:';
    const result = await fetch(url, { headers: { Authorization: `Bearer ${token}` }, signal: AbortSignal.timeout(5_000) });
    assert.equal(result.status, 404, 'The closed room still accepts the issued credential');
    assert.match(await result.text(), /requested room does not exist/);
}

const roster = await api('GET', `${root}/device-presence`, fixture.teacherToken, 200);
assert.ok(roster[0]?.live_view_available, 'Explicit room control must be enabled');
const device = roster[0].device_id;
const viewer = `${root}/live-view/${device}`;
const credential = await api('POST', viewer, fixture.teacherToken, 201);
const { id } = credential;
let watcher;
let capture;
try {
    const offer = await api('GET', publisher, fixture.deviceToken, 200);
    assert.equal(offer.id, id);
    await api('PUT', publisher, fixture.deviceToken, 409, id);
    const publish = await api('POST', publisher, fixture.deviceToken, 200, id);
    await api('POST', publisher, fixture.deviceToken, 409, id);
    watcher = signalSocket(credential);
    capture = signalSocket(publish);
    await Promise.all([waitEvent(watcher, 'open'), waitEvent(capture, 'open')]);
    await api('PUT', viewer, fixture.teacherToken, 204, id);
    await api('PUT', publisher, fixture.deviceToken, 204, id);

    const closed = Promise.all([waitEvent(watcher, 'close'), waitEvent(capture, 'close')]);
    const start = performance.now();
    if (process.env.PHASE6_LIVE_REVOKE === '1') {
        const password = readFileSync(resolve(state, 'admin-password'), 'utf8').trimEnd();
        const admin = await api('POST', '/api/v1/auth/login', '', 200, '', {
            username: process.env.PHASE2_ADMIN_USERNAME ?? 'admin', password,
        });
        await api('DELETE', `/api/v1/devices/${device}`, admin.token, 204);
        await closed;
        await api('PUT', publisher, fixture.deviceToken, 401, id);
        await api('POST', '/api/v1/auth/logout', admin.token, 204);
    } else {
        await api('DELETE', root, fixture.teacherToken, 204);
        await closed;
        await api('PUT', publisher, fixture.deviceToken, 404, id);
    }
    const elapsed = performance.now() - start;
    await api('PUT', viewer, fixture.teacherToken, 404, id);
    await Promise.all([cannotRejoin(credential), cannotRejoin(publish)]);
    console.log(`LiveKit closed both participant sockets in ${elapsed.toFixed(1)} ms. Both issued credentials were denied rejoin.`);
} finally {
    watcher?.close();
    capture?.close();
    const cleanup = await fetch(new URL(root, origin), {
        method: 'DELETE', headers: { Authorization: `Bearer ${fixture.teacherToken}` },
        signal: AbortSignal.timeout(8_000),
    });
    assert.equal(cleanup.status, 204, 'Could not end the disposable class session');
}
