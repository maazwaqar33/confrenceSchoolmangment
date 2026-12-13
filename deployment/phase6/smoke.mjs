import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';

const origin = new URL(process.env.PHASE2_API_ORIGIN ?? 'https://127.0.0.1:8444');
assert.equal(origin.protocol, 'https:');
const state = resolve(process.env.PHASE2_STATE_DIR ?? 'deployment/native-linux/lab-state');
const v1 = '/api/v1';

async function api(method, path, { token, body, lease, jpeg, status = 200 } = {}) {
    const response = await fetch(new URL(v1 + path, origin), {
        method,
        redirect: 'error',
        signal: AbortSignal.timeout(12_000),
        headers: {
            ...(token && { Authorization: `Bearer ${token}` }),
            ...(body && { 'Content-Type': 'application/json' }),
            ...(jpeg && { 'Content-Type': 'image/jpeg' }),
            ...(lease && { 'X-Preview-Lease': lease }),
        },
        body: jpeg ?? (body === undefined ? undefined : JSON.stringify(body)),
    });
    assert.equal(response.status, status, `${method} ${path}`);
    if (response.ok && response.status !== 204) return response.json();
    await response.arrayBuffer();
    return undefined;
}

async function login(username, password) {
    return (await api('POST', '/auth/login', { body: { username, password } })).token;
}

const admin = await login(process.env.PHASE2_ADMIN_USERNAME ?? 'admin',
    readFileSync(process.env.CLASSROOM_BOOTSTRAP_PASSWORD_FILE ?? resolve(state, 'admin-password'), 'utf8').trimEnd());
const suffix = randomBytes(5).toString('hex');
const password = randomBytes(24).toString('base64url');
async function makeAccount(role, label) {
    const username = `${label}-${suffix}`;
    const account = await api('POST', '/accounts', { token: admin, body: { username, password, role }, status: 201 });
    return { id: account.id, token: await login(username, password) };
}

const classroom = await api('POST', '/classrooms', {
    token: admin, body: { name: `Device status lab ${suffix}` }, status: 201,
});
const root = `/classrooms/${classroom.id}`;
const invite = id => api('PUT', `${root}/members/${id}`, { token: admin, status: 204 });
const teacher = await makeAccount('teacher', 'status-teacher');
await invite(teacher.id);
let session = await api('PUT', `${root}/sessions/active`, { token: teacher.token, status: 201 });
const presence = current => `${root}/sessions/${current.id}/device-presence`;
const devices = [];
const students = [];
for (let group = 1; group <= 6; group++) {
    const student = await makeAccount('student', `status-student-${group}`);
    students.push(student);
    await invite(student.id);
    for (let index = 1; index <= 5; index++) {
        const enrollment = await api('POST', `${root}/enrollments`, {
            token: admin, body: { student_id: student.id }, status: 201,
        });
        const label = `Lab tablet ${String(devices.length + 1).padStart(2, '0')}`;
        devices.push(await api('POST', '/enrollments/redeem', {
            token: student.token, body: { code: enrollment.code, label }, status: 201,
        }));
    }
}

await api('GET', presence(session), { token: students[0].token, status: 403 });
let roster = await api('GET', presence(session), { token: teacher.token });
assert.equal(roster.length, 30);
assert.ok(roster.every(device => device.status === 'unseen'));
const start = performance.now();
const timings = await Promise.all(devices.map(async ({ token }) => {
    const requestStart = performance.now();
    await api('POST', '/device/heartbeat', { token, status: 204 });
    return performance.now() - requestStart;
}));
const elapsed = performance.now() - start;
const readStart = performance.now();
roster = await api('GET', presence(session), { token: teacher.token });
const rosterMs = performance.now() - readStart;
assert.equal(roster.length, 30);
assert.ok(roster.every(device => device.status === 'online' && device.last_seen_at));

const sampleFile = process.env.PHASE6_SAMPLE_THUMBNAIL_FILE;
if (sampleFile) {
    const jpeg = readFileSync(sampleFile);
    const thumbnailRoute = '/device/thumbnail';
    const leases = await Promise.all(devices.map(({ token }) => api('POST', thumbnailRoute, { token, status: 201 })));
    const previewStart = performance.now();
    const uploads = await Promise.all(devices.map(async ({ token }, index) => {
        const started = performance.now();
        await api('PUT', thumbnailRoute, { token, lease: leases[index].lease, jpeg, status: 204 });
        return performance.now() - started;
    }));
    uploads.sort((a, b) => a - b);
    const previews = `${presence(session)}?previews=true`;
    const readStart = performance.now();
    const frames = await api('GET', previews, { token: teacher.token });
    const readMs = performance.now() - readStart;
    assert.equal(frames.length, 30);
    const expected = jpeg.toString('base64');
    assert.ok(frames.every(device => device.thumbnail_jpeg === expected));
    await api('GET', previews, { token: students[0].token, status: 403 });
    await api('DELETE', thumbnailRoute, { token: devices[0].token, lease: leases[0].lease, status: 204 });
    const stopped = await api('GET', previews, { token: teacher.token });
    assert.equal(stopped.filter(device => device.thumbnail_jpeg).length, 29);
    console.log(`30 synthetic previews (${jpeg.length} bytes each): upload median ${((uploads[14] + uploads[15]) / 2).toFixed(2)} ms, p95 ${uploads[28].toFixed(2)} ms, roster read ${readMs.toFixed(2)} ms, exercise ${Math.round(performance.now() - previewStart)} ms.`);
}

await api('DELETE', `${root}/sessions/${session.id}`, { token: teacher.token, status: 204 });
await api('GET', presence(session), { token: teacher.token, status: 404 });
await api('POST', '/device/heartbeat', { token: devices[0].token, status: 409 });
session = await api('PUT', `${root}/sessions/active`, { token: teacher.token, status: 201 });
roster = await api('GET', presence(session), { token: teacher.token });
assert.ok(roster.length === 30 && roster.every(device => device.status === 'unseen'));

if (process.env.PHASE6_CLIENT_FIXTURE) {
    writeFileSync(process.env.PHASE6_CLIENT_FIXTURE, JSON.stringify({
        classroom: classroom.id,
        session: session.id,
        teacherToken: teacher.token,
        deviceToken: devices[0].token,
    }), { mode: 0o600, flag: 'wx' });
} else {
    await api('DELETE', `${root}/sessions/${session.id}`, { token: teacher.token, status: 204 });
    await api('POST', '/auth/logout', { token: teacher.token, status: 204 });
}
for (const token of [admin, ...students.map(student => student.token)]) {
    await api('POST', '/auth/logout', { token, status: 204 });
}
timings.sort((a, b) => a - b);
const median = (timings[14] + timings[15]) / 2;
console.log(`30/30 synthetic devices checked in. Burst ${elapsed.toFixed(2)} ms, median ${median.toFixed(2)} ms, p95 ${timings[28].toFixed(2)} ms, roster read ${rosterMs.toFixed(2)} ms.`);
