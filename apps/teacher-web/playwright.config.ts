import { defineConfig } from '@playwright/test';

const runningPreview = process.env.TEACHER_TEST_URL;

export default defineConfig({
    testDir: 'tests',
    workers: 1,
    use: {
        baseURL: runningPreview ?? 'http://127.0.0.1:4176',
        launchOptions: { executablePath: process.env.TEACHER_BROWSER_PATH },
    },
    webServer: runningPreview ? undefined : {
        command: 'npm run preview -- --host 127.0.0.1 --port 4176 --strictPort',
        url: 'http://127.0.0.1:4176',
    },
});
