import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { Agent, request } from 'node:https';

const origin = new URL(process.env.PHASE2_API_ORIGIN ?? 'https://127.0.0.1:8444');
assert.equal(origin.protocol, 'https:');
const lab = name => process.env.PHASE2_STATE_DIR ? resolve(process.env.PHASE2_STATE_DIR, name)
    : new URL(`../native-linux/lab-state/${name}`, import.meta.url);
const agent = new Agent({ ca: readFileSync(lab('ca.crt')), keepAlive: true, maxSockets: 8 });
const conferenceURL = process.env.PHASE3_LIVEKIT_URL;
const conferenceCAFile = process.env.PHASE3_LIVEKIT_CA_FILE;
const testProjection = process.env.PHASE4_PROJECTION === '1';
assert.equal(Boolean(conferenceURL), Boolean(conferenceCAFile), 'Set both conference smoke settings');
if (testProjection) assert.ok(conferenceURL, 'Set LiveKit WSS and CA settings to test projection');

async function call(method, path, { token, body, status = 200, noStore = false } = {}) {
    const payload = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
    const headers = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    if (payload) {
        headers['Content-Type'] = 'application/json';
        headers['Content-Length'] = payload.length;
    }
    return new Promise((resolve, reject) => {
        const options = { method, headers, agent, signal: AbortSignal.timeout(10000) };
        const req = request(new URL(path, origin), options, response => {
            const chunks = [];
            response.on('data', chunk => chunks.push(chunk));
            response.once('error', reject);
            response.once('end', () => {
                try {
                    assert.equal(response.statusCode, status, `${method} ${path}`);
                    if (noStore) assert.equal(response.headers['cache-control'], 'no-store');
                    resolve(chunks.length ? JSON.parse(Buffer.concat(chunks)) : undefined);
                } catch (error) {
                    reject(error);
                }
            });
        });
        req.once('error', reject);
        req.end(payload);
    });
}

async function joinSignaling(credential) {
    assert.equal(credential.server_url, conferenceURL);
    assert.ok(Date.parse(credential.expires_at) > Date.now(), 'Expected an unexpired credential');
    const url = new URL('/rtc?protocol=15&auto_subscribe=0', conferenceURL);
    assert.equal(url.protocol, 'wss:');
    url.protocol = 'https:';
    const ca = readFileSync(conferenceCAFile);
    const status = await new Promise((resolve, reject) => {
        request(url, {
            ca,
            signal: AbortSignal.timeout(5000),
            headers: {
                Authorization: `Bearer ${credential.token}`,
                Connection: 'Upgrade',
                Upgrade: 'websocket',
                'Sec-WebSocket-Version': '13',
                'Sec-WebSocket-Key': randomBytes(16).toString('base64'),
            },
        }).once('upgrade', (response, socket) => {
            socket.destroy();
            resolve(response.statusCode);
        }).once('response', response => {
            response.resume();
            resolve(response.statusCode);
        }).once('error', reject).end();
    });
    assert.equal(status, 101, 'LiveKit rejected the conference credential');
}

const v1 = '/api/v1';
const logIn = async (username, password) => {
    const started = performance.now();
    const result = await call('POST', `${v1}/auth/login`, { body: { username, password } });
    loginTimes.push(performance.now() - started);
    return result.token;
};
const loginTimes = [];
const suffix = randomBytes(5).toString('hex');

try {
    await call('GET', '/healthz');
    await call('GET', `${v1}/classrooms`, { status: 401 });
    const adminPassword = readFileSync(process.env.CLASSROOM_BOOTSTRAP_PASSWORD_FILE ?? lab('admin-password'), 'utf8').replace(/\r?\n$/, '');
    const admin = await logIn(process.env.PHASE2_ADMIN_USERNAME ?? 'admin', adminPassword);
    const create = (path, body) => call('POST', `${v1}${path}`, { token: admin, body, status: 201 });
    const fixturePassword = randomBytes(24).toString('base64url');
    const teacher = await create('/accounts', { username: `teacher-${suffix}`, password: fixturePassword, role: 'teacher' });
    const student = await create('/accounts', { username: `student-${suffix}`, password: fixturePassword, role: 'student' });
    const outsider = await create('/accounts', { username: `outside-${suffix}`, password: fixturePassword, role: 'student' });
    const classroom = await create('/classrooms', { name: `Phase 2 smoke ${suffix}` });
    const root = `${v1}/classrooms/${classroom.id}`;
    for (const account of [teacher, student]) {
        await call('PUT', `${root}/members/${account.id}`, { token: admin, status: 204 });
    }
    const teacherToken = await logIn(teacher.username, fixturePassword);
    const studentToken = await logIn(student.username, fixturePassword);
    const outsiderToken = await logIn(outsider.username, fixturePassword);
    const active = `${root}/sessions/active`;
    await call('PUT', active, { token: studentToken, status: 404 });
    const session = await call('PUT', active, { token: teacherToken, status: 201 });
    const duplicate = await call('PUT', active, { token: teacherToken });
    assert.equal(duplicate.id, session.id);
    await call('GET', active, { token: outsiderToken, status: 404 });
    const conference = `${root}/sessions/${session.id}/conference-token`;
    const projection = `${root}/sessions/${session.id}/projection-token`;
    const conferenceTimes = [];
    let displayToken;
    if (conferenceURL) {
        await call('POST', conference, { status: 401 });
        await call('POST', conference, { token: outsiderToken, status: 404 });
        await call('POST', conference, { token: admin, status: 403 });
        for (const token of [teacherToken, studentToken]) {
            const credential = await call('POST', conference, { token, noStore: true });
            await joinSignaling(credential);
        }
        for (let i = 0; i < 30; i++) {
            const started = performance.now();
            await call('POST', conference, { token: studentToken });
            conferenceTimes.push(performance.now() - started);
        }
    }
    if (testProjection) {
        const display = await create('/accounts', { username: `display-${suffix}`, password: fixturePassword, role: 'display' });
        await call('PUT', `${root}/members/${display.id}`, { token: admin, status: 204 });
        displayToken = await logIn(display.username, fixturePassword);
        await call('POST', projection, { token: studentToken, status: 403 });
        await call('POST', conference, { token: displayToken, status: 403 });
        for (const token of [teacherToken, displayToken]) {
            await joinSignaling(await call('POST', projection, { token, noStore: true }));
        }
    }
    const join = `${root}/sessions/${session.id}/attendance/me`;
    const joinTimes = [];
    const reads = [];
    for (let i = 0; i < 5; i++) {
        const batch = Array.from({ length: 6 }, async () => {
            const started = performance.now();
            const result = await call('GET', active, { token: studentToken });
            assert.equal(result.id, session.id);
            reads.push(performance.now() - started);
        });
        await Promise.all(batch);
    }
    for (let i = 0; i < 30; i++) {
        const started = performance.now();
        const result = await call('PUT', join, { token: studentToken });
        assert.equal(result.session_id, session.id);
        joinTimes.push(performance.now() - started);
    }
    const enrollment = await call('POST', `${root}/enrollments`, {
        token: admin, body: { student_id: student.id }, status: 201,
    });
    const redeem = `${v1}/enrollments/redeem`;
    const body = { code: enrollment.code, label: 'Smoke tablet' };
    await call('POST', redeem, { token: outsiderToken, body, status: 404 });
    const enrolled = await call('POST', redeem, { token: studentToken, body, status: 201 });
    assert.equal(enrolled.device.mode, 'standard');
    await call('POST', redeem, { token: studentToken, body, status: 404 });
    await call('GET', `${v1}/device/me`, { token: enrolled.token });
    await call('DELETE', `${v1}/devices/${enrolled.device.id}`, { token: admin, status: 204 });
    await call('GET', `${v1}/device/me`, { token: enrolled.token, status: 401 });
    await call('DELETE', `${root}/sessions/${session.id}`, { token: teacherToken, status: 204 });
    await call('GET', active, { token: studentToken, status: 404 });
    if (conferenceURL) await call('POST', conference, { token: studentToken, status: 404 });
    if (testProjection) {
        await call('POST', projection, { token: teacherToken, status: 404 });
        await call('POST', projection, { token: displayToken, status: 404 });
    }
    for (const token of [teacherToken, studentToken, outsiderToken, admin, displayToken].filter(Boolean)) {
        await call('POST', `${v1}/auth/logout`, { token, status: 204 });
        await call('GET', `${v1}/auth/me`, { token, status: 401 });
    }

    function summary(label, samples) {
        const sorted = samples.toSorted((a, b) => a - b);
        const at = p => sorted[Math.ceil(sorted.length * p) - 1].toFixed(2);
        console.log(`${label} (${sorted.length}) median ${at(0.5)} ms, p95 ${at(0.95)} ms`);
    }
    console.log('Phase 2 HTTPS smoke passed. Synthetic room, enrollment, revocation, and access checks completed.');
    summary('Login', loginTimes);
    summary('Active-session read', reads);
    summary('Idempotent attendance', joinTimes);
    if (conferenceURL) {
        console.log('Conference HTTPS and LiveKit WSS smoke passed for the assigned teacher and student.');
        summary('Conference credential', conferenceTimes);
    }
    if (testProjection) console.log('Projection access passed for the assigned teacher and display.');
} finally {
    agent.destroy();
}
