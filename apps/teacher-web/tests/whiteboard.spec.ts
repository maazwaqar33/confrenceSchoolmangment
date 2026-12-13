import { expect, test, type WebSocketRoute } from '@playwright/test';

test('draws, exports, resumes and clears a whiteboard after access ends', async ({ page }, info) => {
    const root = '/api/v1/classrooms/20/sessions';
    const board = `${root}/52/whiteboard`;
    const receivedCursors: number[] = [];
    let socket: WebSocketRoute;
    let operations = 0;
    await page.route(`**${root}/active`, route => route.fulfill({ json: { id: '52' } }));
    await page.route(`**${root}/52/device-presence`, route => route.fulfill({ json: [] }));
    await page.routeWebSocket(`**${board}/events`, route => {
        socket = route;
        expect(new URL(route.url()).search).toBe('');
        route.onMessage(message => {
            const { token, after } = JSON.parse(String(message));
            expect(token).toBe('synthetic-teacher-fixture');
            receivedCursors.push(after);
            route.send(JSON.stringify({ after, ready: true, events: [] }));
        });
    });
    await page.route(`**${board}/operations`, route => {
        expect(route.request().headers().authorization).toBe('Bearer synthetic-teacher-fixture');
        const operation = route.request().postDataJSON();
        operations++;
        if (operations === 1) {
            expect(operation.kind).toBe('stroke');
            expect(operation.color).toBe('teal');
            expect(operation.points.length).toBeGreaterThan(1);
        }
        socket.send(JSON.stringify({ after: operations - 1, ready: true,
            events: [{ ...operation, revision: operations }] }));
        return route.fulfill({ status: 201, json: { revision: operations, ...operation } });
    });

    await page.setViewportSize({ width: 1366, height: 950 });
    await page.goto('/');
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    await page.getByRole('button', { name: 'Open whiteboard' }).click();
    await expect(page.getByRole('status')).toHaveText('Connected · Board is empty');
    await page.getByRole('button', { name: 'Teal' }).click();
    const surface = page.getByLabel('Draw on the shared whiteboard');
    const bounds = (await surface.boundingBox())!;
    await page.mouse.move(bounds.x + 60, bounds.y + 100);
    await page.mouse.down();
    await page.mouse.move(bounds.x + 180, bounds.y + 175, { steps: 16 });
    await page.mouse.up();
    await expect(page.getByRole('button', { name: 'Export SVG' })).toBeEnabled();
    const [download] = await Promise.all([
        page.waitForEvent('download'), page.getByRole('button', { name: 'Export SVG' }).click(),
    ]);
    expect(download.suggestedFilename()).toBe('classroom-whiteboard.svg');
    await page.screenshot({ path: info.outputPath('whiteboard-landscape.png') });
    await page.setViewportSize({ width: 390, height: 820 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
    await page.screenshot({ path: info.outputPath('whiteboard-portrait.png') });

    await socket!.close({ code: 1012 });
    await expect(page.getByRole('status')).toHaveText('Reconnecting');
    await expect(page.getByRole('button', { name: 'Clear board' })).toBeDisabled();
    await expect.poll(() => receivedCursors).toEqual([0, 1]);
    await expect(page.getByRole('status')).toHaveText('Connected');
    page.once('dialog', dialog => dialog.accept());
    await page.getByRole('button', { name: 'Clear board' }).click();
    await expect(page.getByRole('status')).toHaveText('Connected · Board is empty');
    await socket!.close({ code: 1008 });
    await expect(page.getByRole('status')).toHaveText('Classroom access ended');
    await expect(page.getByRole('button', { name: 'Export SVG' })).toBeDisabled();
});
