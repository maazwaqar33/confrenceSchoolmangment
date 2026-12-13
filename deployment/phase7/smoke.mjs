import assert from 'node:assert/strict';
import { randomBytes, randomUUID } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

const origin = new URL(process.env.PHASE2_API_ORIGIN ?? 'https://127.0.0.1:8444');
assert.equal(origin.protocol, 'https:');
const state = resolve(process.env.PHASE2_STATE_DIR ?? 'deployment/native-linux/lab-state');
const suffix = randomBytes(5).toString('hex');
const password = randomBytes(24).toString('base64url');

async function api(method, path, token, body, status = 200) {
    const response = await fetch(new URL(`/api/v1${path}`, origin), {
        method, redirect: 'error', signal: AbortSignal.timeout(8_000),
        headers: {
            ...(token && { Authorization: `Bearer ${token}` }),
            ...(body && { 'Content-Type': 'application/json' }),
        },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    assert.equal(response.status, status, `${method} ${path}`);
    if (response.ok && response.status !== 204) return response.json();
    await response.arrayBuffer();
}

const serverPassword = readFileSync(process.env.CLASSROOM_BOOTSTRAP_PASSWORD_FILE ?? resolve(state, 'admin-password'), 'utf8').trimEnd();
const admin = (await api('POST', '/auth/login', null,
    { username: process.env.PHASE2_ADMIN_USERNAME ?? 'admin', password: serverPassword })).token;
const classroom = await api('POST', '/classrooms', admin, { name: `Whiteboard lab ${suffix}` }, 201);
const root = `/classrooms/${classroom.id}`;

async function account(role, assigned = true) {
    const username = `${role}-${randomBytes(5).toString('hex')}`;
    const { id } = await api('POST', '/accounts', admin, { username, password, role }, 201);
    if (assigned) await api('PUT', `${root}/members/${id}`, admin, undefined, 204);
    const { token } = await api('POST', '/auth/login', null, { username, password });
    return { id, username, token };
}

const teacher = await account('teacher');
const student = await account('student');
const revoked = await account('student');
const outsider = await account('teacher', false);
const session = await api('PUT', `${root}/sessions/active`, teacher.token, undefined, 201);
const sessionPath = `${root}/sessions/${session.id}`;
const operations = `${sessionPath}/whiteboard/operations`;
const sockets = new Set();

function listen(token, after = 0) {
    const address = new URL(`/api/v1${sessionPath}/whiteboard/events`, origin);
    address.protocol = 'wss:';
    const socket = new WebSocket(address);
    sockets.add(socket);
    const batches = [];
    let closeCode;
    socket.addEventListener('open', () => socket.send(JSON.stringify({ token, after })), { once: true });
    socket.addEventListener('message', ({ data }) => batches.push({ at: performance.now(), ...JSON.parse(data) }));
    socket.addEventListener('close', ({ code }) => { closeCode = code; sockets.delete(socket); }, { once: true });
    return { batches, closed: () => closeCode, stop: () => socket.close() };
}

async function until(read, label) {
    const deadline = performance.now() + 8_000;
    do {
        const result = read();
        if (result !== undefined) return result;
        await delay(5);
    } while (performance.now() < deadline);
    assert.fail(`Timed out waiting for ${label}`);
}

try {
    const receiver = listen(student.token);
    const bad = listen(outsider.token);
    assert.equal(await until(bad.closed, 'outside classroom denial'), 1008);
    assert.equal(bad.batches.length, 0);
    await until(() => receiver.batches.find(batch => batch.ready), 'ready board');
    const member = listen(revoked.token);
    await until(() => member.batches.find(batch => batch.ready), 'assigned student');
    await api('DELETE', `${root}/members/${revoked.id}`, admin, undefined, 204);
    assert.equal(await until(member.closed, 'forced membership close'), 1008);

    const timings = [];
    for (let index = 0; index < 72; index++) {
        const stroke = { id: randomUUID(), kind: 'stroke', color: 'teal',
            points: Array.from({ length: 20 }, (_, point) => ({ x: 50 + point * 40, y: 50 + index * 11 })) };
        const start = performance.now();
        const event = await api('POST', operations, index % 2 ? student.token : teacher.token, stroke, 201);
        assert.equal(event.revision, index + 1);
        const batch = await until(() => receiver.batches.find(item => item.events.some(update => update.id === stroke.id)), 'stroke');
        timings.push(batch.at - start);
    }
    receiver.stop();
    const snapshotStart = performance.now();
    const snapshot = listen(teacher.token);
    const finalBatch = await until(() => snapshot.batches.find(item => item.ready), 'snapshot');
    assert.deepEqual(snapshot.batches.map(batch => batch.events.length), [64, 8]);
    assert.deepEqual(snapshot.batches.flatMap(batch => batch.events.map(event => event.revision)),
        Array.from({ length: 72 }, (_, index) => index + 1));
    await api('POST', operations, teacher.token, { id: randomUUID(), kind: 'clear' }, 201);
    const resumed = listen(student.token, 60);
    const clean = await until(() => resumed.batches.find(item => item.ready), 'clear reset');
    assert.equal(clean.after, 73);
    assert.equal(clean.reset, true);
    assert.equal(clean.events.length, 0);

    timings.sort((a, b) => a - b);
    const median = (timings[35] + timings[36]) / 2;
    const p95 = timings[Math.ceil(timings.length * 0.95) - 1];
    console.log(`72 local HTTPS-to-WSS samples: median ${median.toFixed(2)} ms, p95 ${p95.toFixed(2)} ms.`);
    console.log(`72-stroke snapshot: ${(finalBatch.at - snapshotStart).toFixed(2)} ms, 2 batches.`);
    if (process.env.PHASE7_CLIENT_FIXTURE) {
        writeFileSync(process.env.PHASE7_CLIENT_FIXTURE, JSON.stringify({
            classroom: classroom.id, session: session.id, teacherToken: teacher.token, studentToken: student.token,
        }), { flag: 'wx', mode: 0o600 });
    } else {
        await api('DELETE', sessionPath, teacher.token, undefined, 204);
        assert.equal(await until(snapshot.closed, 'class end'), 1008);
        assert.equal(await until(resumed.closed, 'class end'), 1008);
    }
} finally {
    for (const socket of sockets) socket.close();
}
