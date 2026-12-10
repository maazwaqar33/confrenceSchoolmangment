import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdirSync, writeFileSync } from 'node:fs';
import { isIPv4 } from 'node:net';
import { fileURLToPath } from 'node:url';

const state = fileURLToPath(new URL('./lab-state/', import.meta.url));
const nodeIp = process.env.PHASE0_NODE_IP ?? '127.0.0.1';
if (!isIPv4(nodeIp)) throw new Error('PHASE0_NODE_IP must be an IPv4 address');
const openssl = process.env.PHASE0_OPENSSL ?? 'openssl';
const key = randomBytes(12).toString('hex');
const secret = randomBytes(32).toString('hex');
const names = [...new Set(['127.0.0.1', '10.0.2.2', nodeIp])];
const san = ['DNS:localhost', 'DNS:gateway', ...names.map(ip => `IP:${ip}`)].join(',');

// Require a fresh directory so a running lab never loses its keys unexpectedly.
mkdirSync(state, { mode: 0o700 });
function runOpenSsl(...args) {
    execFileSync(openssl, args, { cwd: state, stdio: 'pipe' });
}
writeFileSync(`${state}extensions.cnf`, `basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=${san}\n`);
runOpenSsl('req', '-x509', '-newkey', 'rsa:2048', '-noenc', '-days', '7',
    '-subj', '/CN=Classroom Studio Phase 0 Local CA', '-keyout', 'ca.key', '-out', 'ca.crt',
    '-addext', 'basicConstraints=critical,CA:TRUE,pathlen:0', '-addext', 'keyUsage=critical,keyCertSign,cRLSign');
runOpenSsl('req', '-new', '-newkey', 'rsa:2048', '-noenc', '-subj', '/CN=localhost',
    '-keyout', 'gateway.key', '-out', 'gateway.csr');
runOpenSsl('x509', '-req', '-in', 'gateway.csr', '-CA', 'ca.crt', '-CAkey', 'ca.key',
    '-CAcreateserial', '-out', 'gateway.crt', '-days', '7', '-extfile', 'extensions.cnf');
writeFileSync(`${state}credentials.json`, JSON.stringify({ key, secret }), { mode: 0o600 });
writeFileSync(`${state}load.env`, `LIVEKIT_API_KEY=${key}\nLIVEKIT_API_SECRET=${secret}\n`, { mode: 0o600 });
writeFileSync(`${state}livekit.yaml`, `port: 7880
rtc:
  node_ip: ${nodeIp}
  use_external_ip: false
  tcp_port: 7881
  udp_port: 7882
  stun_servers: ["${nodeIp}:3478"]
turn:
  enabled: true
  udp_port: 3478
  domain: localhost
keys:
  "${key}": "${secret}"
logging:
  level: warn
`, { mode: 0o600 });
console.log('Generated temporary lab credentials and a seven-day local CA.');
