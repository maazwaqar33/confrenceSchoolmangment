import { createHmac, randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { resolve } from 'node:path';

const { key, secret } = JSON.parse(readFileSync(process.env.PHASE0_STATE_DIR ? resolve(process.env.PHASE0_STATE_DIR, 'credentials.json') : new URL('./lab-state/credentials.json', import.meta.url)));

// This signs disposable lab tokens. The product issuer will enforce classroom membership.
export function token({ signingKey = secret, expiresIn = 60, roomJoin = true, canPublish = false } = {}) {
    const now = Math.floor(Date.now() / 1000);
    const encode = value => Buffer.from(JSON.stringify(value)).toString('base64url');
    const header = encode({ alg: 'HS256', typ: 'JWT' });
    const video = { room: 'phase0-presentation', roomJoin, canSubscribe: !canPublish, canPublish, canPublishData: false };
    if (canPublish) video.canPublishSources = ['screen_share'];
    const claims = encode({
        iss: key,
        sub: `probe-${randomUUID()}`,
        nbf: expiresIn < 0 ? now - 1200 : now - 2,
        exp: now + expiresIn,
        video,
    });
    const signature = createHmac('sha256', signingKey).update(`${header}.${claims}`).digest('base64url');
    return `${header}.${claims}.${signature}`;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
    const role = process.argv[2];
    if (role !== 'screen' && role !== 'viewer') {
        throw new Error('Specify screen or viewer for the synthetic room.');
    }
    process.stdout.write(token({ canPublish: role === 'screen', expiresIn: 300 }));
}
