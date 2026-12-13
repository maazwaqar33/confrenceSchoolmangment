import assert from 'node:assert/strict';
import { randomBytes, randomUUID } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';

const origin = new URL(process.env.PHASE2_API_ORIGIN ?? 'https://127.0.0.1:8444');
assert.equal(origin.protocol, 'https:');
const state = resolve(process.env.PHASE2_STATE_DIR ?? 'deployment/native-linux/lab-state');
const v1 = '/api/v1';

function pdf(label) {
    const pages = [1, 2].map(page => `BT /F1 24 Tf 60 460 Td (Geometry workshop) Tj 0 -40 Td (${label} - page ${page}) Tj ET`);
    const objects = [
        '<< /Type /Catalog /Pages 2 0 R >>',
        '<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>',
        ...[5, 6].map(ref => `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 640 520] /Resources << /Font << /F1 7 0 R >> >> /Contents ${ref} 0 R >>`),
        ...pages.map(page => `<< /Length ${page.length} >>\nstream\n${page}\nendstream`),
        '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
    ];
    let source = '%PDF-1.4\n';
    const offsets = objects.map((body, index) => {
        const offset = source.length;
        source += `${index + 1} 0 obj\n${body}\nendobj\n`;
        return offset;
    });
    return Buffer.from(source + `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n` +
        offsets.map(value => `${String(value).padStart(10, '0')} 00000 n \n`).join('') +
        `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${source.length}\n%%EOF\n`, 'ascii');
}

async function call(method, path, { token, body, bytes, headers, status = 200 } = {}) {
    const response = await fetch(new URL(path, origin), {
        method,
        redirect: 'error',
        signal: AbortSignal.timeout(10_000),
        headers: {
            ...(token && { Authorization: `Bearer ${token}` }),
            ...(body && { 'Content-Type': 'application/json' }),
            ...headers,
        },
        body: bytes ?? (body === undefined ? undefined : JSON.stringify(body)),
    });
    assert.equal(response.status, status, `${method} ${path}`);
    return response;
}

const login = async (username, password) => (await (await call('POST', `${v1}/auth/login`, {
    body: { username, password },
})).json()).token;
const admin = await login(process.env.PHASE2_ADMIN_USERNAME ?? 'admin',
    readFileSync(process.env.CLASSROOM_BOOTSTRAP_PASSWORD_FILE ?? resolve(state, 'admin-password'), 'utf8').trimEnd());
const suffix = randomBytes(5).toString('hex');
const password = randomBytes(24).toString('base64url');
const makeAccount = async (role, label) => {
    const username = `${label}-${suffix}`;
    return (await call('POST', `${v1}/accounts`, { token: admin, body: { username, password, role }, status: 201 })).json();
};
const teacher = await makeAccount('teacher', 'pdf-teacher');
const student = await makeAccount('student', 'pdf-reader');
const outsider = await makeAccount('student', 'pdf-outsider');
const teacherToken = await login(teacher.username, password);
const studentToken = await login(student.username, password);
const outsiderToken = await login(outsider.username, password);
const classroom = await (await call('POST', `${v1}/classrooms`, { token: admin, body: { name: `Documents lab ${suffix}` }, status: 201 })).json();
const root = `${v1}/classrooms/${classroom.id}`;
for (const member of [teacher, student]) {
    await call('PUT', `${root}/members/${member.id}`, { token: admin, status: 204 });
}
const session = await (await call('PUT', `${root}/sessions/active`, { token: teacherToken, status: 201 })).json();
const catalog = `${root}/documents`;
const uploadPath = catalog + '?name=Geometry.pdf';
const firstBytes = pdf('First edition');
const uploadHeaders = { 'Content-Type': 'application/pdf', 'Idempotency-Key': randomUUID() };
await call('POST', uploadPath, { token: studentToken, bytes: firstBytes, headers: uploadHeaders, status: 403 });
await call('GET', catalog, { token: outsiderToken, status: 404 });
const uploadStart = performance.now();
const first = await (await call('POST', uploadPath, { token: teacherToken, bytes: firstBytes, headers: uploadHeaders, status: 201 })).json();
const uploadMs = performance.now() - uploadStart;
const retried = await (await call('POST', uploadPath, { token: teacherToken, bytes: firstBytes, headers: uploadHeaders })).json();
assert.deepEqual(retried, first);
const second = await (await call('POST', uploadPath, {
    token: teacherToken, bytes: pdf('Second edition'),
    headers: { ...uploadHeaders, 'Idempotency-Key': randomUUID() }, status: 201,
})).json();
assert.equal(second.version, 2);
assert.deepEqual(await (await call('GET', catalog, { token: studentToken })).json(), [first, second]);

const content = catalog + `/${first.id}/content`;
await call('GET', content, { token: outsiderToken, status: 404 });
const download = await call('GET', content, { token: studentToken });
assert.deepEqual(Buffer.from(await download.arrayBuffer()), firstBytes);
assert.equal(download.headers.get('cache-control'), 'no-store');
assert.match(download.headers.get('content-disposition'), /^attachment;/);
const range = await call('GET', content, { token: studentToken, headers: {
    Range: 'bytes=10-23',
    'If-Range': download.headers.get('etag'),
}, status: 206 });
assert.deepEqual(Buffer.from(await range.arrayBuffer()), firstBytes.subarray(10, 24));

const pagePath = `${root}/sessions/${session.id}/document-page`;
await call('PUT', pagePath, { token: studentToken, body: { document_id: second.id, page: 2 }, status: 403 });
const timings = [];
for (let index = 0; index < 30; index++) {
    const start = performance.now();
    const state = await (await call('PUT', pagePath, {
        token: teacherToken, body: { document_id: second.id, page: index % 2 + 1 },
    })).json();
    assert.equal(state.revision, String(index + 1));
    timings.push(performance.now() - start);
}
const snapshot = await (await call('GET', pagePath, { token: studentToken })).json();
assert.deepEqual(snapshot, { document_id: second.id, page: 2, revision: '30' });
if (process.env.PHASE5_EMULATOR_FIXTURE) {
    writeFileSync(process.env.PHASE5_EMULATOR_FIXTURE,
        JSON.stringify({ classroom: classroom.id, session: session.id, document: second.id, teacherToken, studentToken }),
        { mode: 0o600, flag: 'wx' });
} else {
    await call('DELETE', `${root}/sessions/${session.id}`, { token: teacherToken, status: 204 });
    await call('GET', pagePath, { token: studentToken, status: 404 });
    await call('GET', content, { token: studentToken });
    for (const token of [teacherToken, studentToken, outsiderToken, admin]) {
        await call('POST', `${v1}/auth/logout`, { token, status: 204 });
    }
}
const ordered = timings.toSorted((a, b) => a - b);
console.log(`Document smoke passed. First PDF upload ${uploadMs.toFixed(2)} ms. Page write median ${ordered[14].toFixed(2)} ms, p95 ${ordered[28].toFixed(2)} ms (30 samples).`);
