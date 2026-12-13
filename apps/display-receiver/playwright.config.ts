import { defineConfig } from '@playwright/test';

const runningPreview = process.env.DISPLAY_TEST_URL;

export default defineConfig({
    testDir: 'tests',
    workers: 1,
    use: {
        baseURL: runningPreview ?? 'http://127.0.0.1:4173',
        launchOptions: { executablePath: process.env.DISPLAY_BROWSER_PATH },
    },
    webServer: runningPreview ? undefined : {
        command: 'npm run preview -- --host 127.0.0.1 --strictPort',
        url: 'http://127.0.0.1:4173',
        reuseExistingServer: false,
    },
});
