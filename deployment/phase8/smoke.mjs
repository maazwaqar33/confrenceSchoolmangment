import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

const origin = new URL(process.env.PHASE2_API_ORIGIN ?? 'https://127.0.0.1:8444');
assert.equal(origin.protocol, 'https:');
const state = resolve(process.env.PHASE2_STATE_DIR ?? 'deployment/native-linux/lab-state');
const suffix = randomBytes(5).toString('hex');
const password = randomBytes(24).toString('base64url');

async function api(method, route, token, body, status = 200) {
    const response = await fetch(new URL(`/api/v1${route}`, origin), {
        method, redirect: 'error', signal: AbortSignal.timeout(8_000),
        headers: {
            ...(token && { Authorization: `Bearer ${token}` }),
            ...(body && { 'Content-Type': 'application/json' }),
        },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    assert.equal(response.status, status, `${method} ${route}`);
    if (status !== 204) return response.json();
}

const adminPassword = readFileSync(process.env.CLASSROOM_BOOTSTRAP_PASSWORD_FILE ?? resolve(state, 'admin-password'), 'utf8').trimEnd();
const admin = (await api('POST', '/auth/login', null,
    { username: process.env.PHASE2_ADMIN_USERNAME ?? 'admin', password: adminPassword })).token;
const classroom = await api('POST', '/classrooms', admin, { name: `Quiz lab ${suffix}` }, 201);
const root = `/classrooms/${classroom.id}`;

async function account(label, role, assigned = true) {
    const username = `${label}-${suffix}`;
    const { id } = await api('POST', '/accounts', admin, { username, password, role }, 201);
    if (assigned) await api('PUT', `${root}/members/${id}`, admin, undefined, 204);
    const { token } = await api('POST', '/auth/login', null, { username, password });
    return { username, token };
}

const teacher = await account('quiz-teacher', 'teacher');
const student = await account('quiz-student', 'student');
const late = await account('quiz-late', 'student');
const outside = await account('quiz-outside', 'student', false);
let session = await api('PUT', `${root}/sessions/active`, teacher.token, undefined, 201);
const sessionPath = `${root}/sessions/${session.id}`;
const quizzes = `${sessionPath}/quiz`;

assert.equal((await api('GET', quizzes, student.token)).quiz, null);
await api('GET', quizzes, outside.token, undefined, 404);
const quiz = { title: 'Networking quiz', duration_seconds: 15, questions: [
    { prompt: 'Which network is local?', options: ['LAN', 'Public internet'], correct: 0 },
    { prompt: 'Select option 2', options: ['First', 'Second'], correct: 1 },
] };
const published = await api('POST', quizzes, teacher.token, quiz, 201);
const active = await api('GET', quizzes, student.token);
assert.equal(active.quiz.id, published.quiz.id);
assert.equal(active.quiz.questions.some(question => Object.hasOwn(question, 'correct')), false);
const submission = `${quizzes}/${active.quiz.id}/submission`;
const results = `${quizzes}/${active.quiz.id}/results`;
await api('GET', results, student.token, undefined, 403);
const answers = { answers: [0, 0] };
const receipt = await api('PUT', submission, student.token, answers, 201);
assert.equal(Object.hasOwn(receipt, 'score'), false);
assert.deepEqual(await api('PUT', submission, student.token, answers), receipt);
assert.equal((await api('PUT', submission, student.token, { answers: [0, 1] }, 409)).error.code, 'quiz_submitted');

const timings = [];
for (let i = 0; i < 30; i++) {
    const start = performance.now();
    const snapshot = await api('GET', quizzes, student.token);
    assert.equal(snapshot.quiz.receipt.submitted_at, receipt.submitted_at);
    timings.push(performance.now() - start);
}
const waitMs = Date.parse(published.quiz.closes_at) - Date.parse(published.server_time);
await delay(Math.max(0, waitMs) + 200);
assert.equal((await api('PUT', submission, late.token, { answers: [0, 1] }, 409)).error.code, 'quiz_closed');
assert.deepEqual(await api('PUT', submission, student.token, answers), { ...receipt, score: 1 });
assert.equal((await api('GET', quizzes, student.token)).quiz.receipt.score, 1);
await api('DELETE', sessionPath, teacher.token, undefined, 204);
assert.deepEqual(await api('GET', results, teacher.token), {
    question_count: 2, submissions: [{ student_id: (await api('GET', '/auth/me', student.token)).id,
        username: student.username, score: 1 }],
});
assert.equal((await api('GET', `${quizzes}/history`, teacher.token))[0].id, active.quiz.id);
timings.sort((a, b) => a - b);
console.log(`30 sequential TLS quiz reads: median ${((timings[14] + timings[15]) / 2).toFixed(2)} ms, p95 ${timings[28].toFixed(2)} ms.`);

if (process.env.PHASE8_CLIENT_FIXTURE) {
    session = await api('PUT', `${root}/sessions/active`, teacher.token, undefined, 201);
    writeFileSync(process.env.PHASE8_CLIENT_FIXTURE, JSON.stringify({
        classroom: classroom.id, session: session.id, teacherToken: teacher.token, studentToken: student.token,
    }), { flag: 'wx', mode: 0o600 });
}
