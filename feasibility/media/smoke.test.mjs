import assert from 'node:assert/strict';
import { randomBytes, randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { request } from 'node:https';
import { test } from 'node:test';
import { token } from './token.mjs';

const native = process.env.PHASE0_STATE_DIR;
const origin = new URL(process.env.PHASE0_HTTPS ?? (native ? 'https://127.0.0.1:18443' : 'https://127.0.0.1:8443'));
assert.equal(origin.protocol, 'https:');
const ca = readFileSync(native ? resolve(native, 'ca.crt') : new URL('./lab-state/ca.crt', import.meta.url));

function get(path, bearer, trustedCa = ca, identityHost) {
    return new Promise((resolve, reject) => {
        const options = { ca: trustedCa, signal: AbortSignal.timeout(5000) };
        if (bearer) options.headers = { Authorization: `Bearer ${bearer}` };
        if (identityHost) options.servername = identityHost;
        request(new URL(path, origin), options, response => {
            response.resume();
            response.once('end', () => resolve(response.statusCode));
            response.once('error', reject);
        }).once('error', reject).end();
    });
}

test('trusted local CA and scoped token reach LiveKit through Nginx', async () => {
    assert.equal(await get('/rtc/validate', token()), 200);
});

test('LiveKit upgrades a scoped signaling request to WebSocket over TLS', async () => {
    const status = await new Promise((resolve, reject) => {
        request(new URL('/rtc?protocol=15&auto_subscribe=0', origin), {
            ca,
            signal: AbortSignal.timeout(5000),
            headers: {
                Authorization: `Bearer ${token()}`,
                Connection: 'Upgrade',
                Upgrade: 'websocket',
                'Sec-WebSocket-Version': '13',
                'Sec-WebSocket-Key': randomBytes(16).toString('base64'),
            },
        }).once('upgrade', (response, socket) => {
            resolve(response.statusCode);
            socket.destroy();
        }).once('response', response => {
            response.resume();
            resolve(response.statusCode);
        }).once('error', reject).end();
    });
    assert.equal(status, 101);
});

test('default trust rejects the private CA', async () => {
    await assert.rejects(get('/rtc/validate', token(), null), { code: 'UNABLE_TO_VERIFY_LEAF_SIGNATURE' });
});

test('trusted CA still requires a matching certificate name', async () => {
    await assert.rejects(get('/rtc/validate', token(), ca, 'unlisted.phase0.invalid'), {
        code: 'ERR_TLS_CERT_ALTNAME_INVALID',
    });
});

for (const [reason, bearer] of [
    ['missing', undefined],
    ['expired', token({ expiresIn: -600 })],
    ['incorrectly signed', token({ signingKey: randomUUID() })],
    ['without room join permission', token({ roomJoin: false })],
]) {
    test(`LiveKit rejects tokens that are ${reason}`, async () => {
        assert.equal(await get('/rtc/validate', bearer), 401);
    });
}

test('gateway hides the LiveKit room service', async () => {
    assert.equal(await get('/twirp/livekit.RoomService/ListRooms', token()), 404);
});
