import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdirSync, writeFileSync } from 'node:fs';
import { isIP } from 'node:net';
import { fileURLToPath } from 'node:url';

const state = fileURLToPath(new URL('./lab-state/', import.meta.url));
const openssl = process.env.PHASE2_OPENSSL ?? 'openssl';
const apiName = process.env.PHASE2_API_NAME;
if (apiName && !isIP(apiName) && !/^[a-zA-Z0-9](?:[a-zA-Z0-9.-]{0,251}[a-zA-Z0-9])?$/.test(apiName)) {
    throw new Error('PHASE2_API_NAME must be an IP address or a local DNS name');
}
mkdirSync(state, { mode: 0o700 });
const run = (...args) => execFileSync(openssl, args, { cwd: state, stdio: 'pipe' });
const write = (name, value) => writeFileSync(`${state}${name}`, value, { mode: 0o600 });
const randomSecret = () => randomBytes(24).toString('base64url');

run('req', '-x509', '-newkey', 'rsa:2048', '-noenc', '-days', '14', '-subj', '/CN=Classroom Studio Phase 2 Local CA',
    '-keyout', 'ca.key', '-out', 'ca.crt', '-addext', 'basicConstraints=critical,CA:TRUE,pathlen:0',
    '-addext', 'keyUsage=critical,keyCertSign,cRLSign');

for (const service of ['postgres', 'api']) {
    const names = ['DNS:localhost', 'IP:127.0.0.1'];
    if (service === 'api' && apiName) names.push(`${isIP(apiName) ? 'IP' : 'DNS'}:${apiName}`);
    write(`${service}.cnf`, `basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=${names.join(',')}\n`);
    run('req', '-new', '-newkey', 'rsa:2048', '-noenc', '-subj', '/CN=localhost',
        '-keyout', `${service}.key`, '-out', `${service}.csr`);
    run('x509', '-req', '-in', `${service}.csr`, '-CA', 'ca.crt', '-CAkey', 'ca.key', '-CAcreateserial',
        '-out', `${service}.crt`, '-days', '14', '-extfile', `${service}.cnf`);
}

const owner = randomSecret();
const app = randomSecret();
write('owner-password', owner);
write('api-db-password', app);
write('admin-password', randomSecret());
write('pgpass', `127.0.0.1:55432:classroom:postgres:${owner}\n127.0.0.1:55432:classroom:classroom_api:${app}\n`);
console.log('Generated disposable PostgreSQL and API certificates, database credentials, and a bootstrap password.');
