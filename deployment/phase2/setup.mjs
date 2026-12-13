import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdirSync, writeFileSync } from 'node:fs';
import { resolve, sep } from 'node:path';
import { isIP } from 'node:net';
import { fileURLToPath } from 'node:url';

const state = process.env.PHASE2_STATE_DIR
    ? resolve(process.env.PHASE2_STATE_DIR) + sep
    : fileURLToPath(new URL('../native-linux/lab-state/', import.meta.url));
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

const names = ['DNS:localhost', 'IP:127.0.0.1'];
if (apiName) names.push(`${isIP(apiName) ? 'IP' : 'DNS'}:${apiName}`);
write('api.cnf', `basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=${names.join(',')}\n`);
run('req', '-new', '-newkey', 'rsa:2048', '-noenc', '-subj', '/CN=localhost', '-keyout', 'api.key', '-out', 'api.csr');
run('x509', '-req', '-in', 'api.csr', '-CA', 'ca.crt', '-CAkey', 'ca.key', '-CAcreateserial',
    '-out', 'api.crt', '-days', '14', '-extfile', 'api.cnf');
write('admin-password', randomSecret());
console.log('Generated disposable API certificates and a bootstrap password.');
