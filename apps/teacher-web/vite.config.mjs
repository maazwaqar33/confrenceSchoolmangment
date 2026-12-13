import { readFileSync } from 'node:fs';
import { Agent } from 'node:https';
import { defineConfig } from 'vite';

const address = process.env.TEACHER_API_ORIGIN;
const caFile = process.env.TEACHER_API_CA_FILE;
let proxy;
if (caFile && !address) throw new Error('Set TEACHER_API_ORIGIN with TEACHER_API_CA_FILE');
if (address) {
    const target = new URL(address);
    if (target.protocol !== 'https:' || !target.hostname || target.username || target.password ||
        target.pathname !== '/' || target.search || target.hash) {
        throw new Error('TEACHER_API_ORIGIN must be a trusted HTTPS origin');
    }
    proxy = {
        '^/api/v1/classrooms/[^/]+/sessions/[^/]+/whiteboard/events$': {
            target: target.origin,
            ws: true,
            changeOrigin: false,
            agent: new Agent({ ca: caFile ? readFileSync(caFile) : undefined }),
        },
        '/api': {
            target: target.origin,
            changeOrigin: true,
            agent: new Agent({ ca: caFile ? readFileSync(caFile) : undefined }),
        },
    };
}

export default defineConfig({ preview: { proxy } });
