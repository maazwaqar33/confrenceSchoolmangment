import { spawn } from 'node:child_process';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const [binary, command, ...args] = process.argv.slice(2);
if (!binary || !['migrate', 'bootstrap-admin', 'serve'].includes(command)) {
    throw new Error('Usage: node deployment/phase2/run.mjs <binary> migrate | bootstrap-admin USERNAME | serve');
}
const lab = name => process.env.PHASE2_STATE_DIR ? resolve(process.env.PHASE2_STATE_DIR, name) : fileURLToPath(new URL(`../native-linux/lab-state/${name}`, import.meta.url));
const dsnFile = lab(command === 'serve' ? 'api.dsn' : 'owner.dsn');

const child = spawn(resolve(binary), [command, ...args], {
    stdio: 'inherit',
    env: {
        ...process.env,
        CLASSROOM_MYSQL_DSN_FILE: dsnFile,
        CLASSROOM_BOOTSTRAP_PASSWORD_FILE: process.env.CLASSROOM_BOOTSTRAP_PASSWORD_FILE ?? lab('admin-password'),
        CLASSROOM_TLS_CERT: lab('api.crt'),
        CLASSROOM_TLS_KEY: lab('api.key'),
    },
});
child.on('error', error => {
    console.error(error.message);
    process.exitCode = 1;
});
child.on('exit', code => { process.exitCode = code ?? 1; });
for (const signal of ['SIGINT', 'SIGTERM']) {
    process.on(signal, () => {
        if (process.platform !== 'win32' || signal !== 'SIGINT') child.kill(signal);
    });
}
