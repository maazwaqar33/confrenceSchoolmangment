import { expect, test } from '@playwright/test';

test('publishes a timed quiz, reads marks and returns focus to the quiz control', async ({ page }, info) => {
    const root = '/api/v1/classrooms/20/sessions';
    await page.route(`**${root}/active`, route => route.fulfill({ json: { id: '52' } }));
    await page.route(`**${root}/52/device-presence`, route => route.fulfill({ json: [] }));
    let published = false;
    const now = '2026-12-13T10:00:00Z';
    const quiz = { id: '83', title: 'Networking check', closes_at: '2026-12-13T10:00:45Z' };
    await page.route(`**${root}/52/quiz`, route => {
        if (route.request().method() === 'POST') {
            expect(route.request().postDataJSON()).toEqual({ title: 'Networking check', duration_seconds: 45,
                questions: [{ prompt: 'Which is private?', options: ['Internet', 'LAN'], correct: 1 }] });
            published = true;
        }
        return route.fulfill({ json: { server_time: now, quiz: published ? quiz : null } });
    });
    await page.route(`**${root}/52/quiz/83/results`, route => route.fulfill({ json: {
        question_count: 1, submissions: [{ student_id: '17', username: 'synthetic-student', score: 1 }],
    } }));
    await page.route(`**${root}/52/quiz/history`, route => route.fulfill({ json: [quiz] }));
    await page.setViewportSize({ width: 1366, height: 850 });
    await page.goto('/');
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    await page.getByRole('button', { name: 'Open quizzes' }).click();
    await expect(page.getByText('No quiz has been published in this class.')).toBeVisible();
    await page.getByLabel('Quiz title').fill('Networking check');
    await page.getByLabel('Duration in seconds').fill('45');
    await page.getByLabel('Prompt').fill('Which is private?');
    await page.getByLabel('Option 1').fill('Internet');
    await page.getByLabel('Option 2').fill('LAN');
    await page.getByRole('radio', { name: 'Correct answer' }).nth(1).check();
    await page.screenshot({ path: info.outputPath('quiz-authoring.png') });
    await page.getByRole('button', { name: 'Publish quiz' }).click();
    await expect(page.getByText('Networking check')).toBeVisible();
    await expect(page.getByText(/Time left/)).toBeVisible();
    await page.getByRole('button', { name: 'Quiz history' }).click();
    await expect(page.getByRole('button', { name: 'View results for Networking check' })).toBeVisible();
    await page.getByRole('button', { name: 'Load results' }).click();
    await expect(page.getByRole('region', { name: 'Quiz results' })).toContainText('synthetic-student');
    await expect(page.getByRole('region', { name: 'Quiz results' })).toContainText('1/1');
    await page.setViewportSize({ width: 390, height: 820 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
    await page.screenshot({ path: info.outputPath('quiz-results-portrait.png') });
    await page.getByRole('button', { name: 'Back to devices' }).click();
    await expect(page.getByRole('button', { name: 'Open quizzes' })).toBeFocused();
});
