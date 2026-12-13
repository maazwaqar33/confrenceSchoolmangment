import { expect, test } from '@playwright/test';

test('shows classroom check-ins across screen sizes and clears credentials on disconnect', async ({ page }, info) => {
    await page.route('**/api/v1/classrooms/20/sessions/active', route => route.fulfill({ json: { id: '52' } }));
    await page.route('**/api/v1/classrooms/20/sessions/52/device-presence', route => route.fulfill({
        json: [
            { device_id: '1', student_id: '11', label: 'Lab tablet 01', status: 'online', last_seen_at: '2026-12-13T09:00:00Z' },
            { device_id: '2', student_id: '12', label: 'Lab tablet 02', status: 'offline', last_seen_at: '2026-12-13T08:45:00Z' },
            { device_id: '3', student_id: '13', label: 'Lab tablet 03', status: 'unseen' },
        ],
    }));
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/');
    await page.keyboard.press('Tab');
    await expect(page.getByLabel('Classroom ID')).toBeFocused();
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    const roster = page.getByRole('region', { name: 'Enrolled classroom devices' });
    await expect(roster).toContainText('1 online of 3 shown');
    await expect(roster).toContainText('Awaiting first check-in');
    await page.screenshot({ path: info.outputPath('teacher-landscape.png') });
    await page.setViewportSize({ width: 390, height: 820 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
    await page.screenshot({ path: info.outputPath('teacher-portrait.png') });
    await page.getByRole('button', { name: 'Disconnect' }).click();
    await expect(page.getByLabel('Teacher access token')).toHaveValue('');
    await expect(roster).toBeHidden();
});

test('clears the previous roster when classroom access is removed', async ({ page }) => {
    let allowed = true;
    await page.route('**/api/v1/classrooms/20/sessions/active', route => route.fulfill(
        allowed ? { json: { id: '52' } } : { status: 404, json: { error: {} } },
    ));
    await page.route('**/api/v1/classrooms/20/sessions/52/device-presence', route => route.fulfill({ json: [] }));
    await page.goto('/');
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    await expect(page.getByText('No enrolled devices in this classroom.')).toBeVisible();
    allowed = false;
    await page.getByRole('button', { name: 'Refresh status' }).click();
    await expect(page.getByRole('alert')).toContainText('no active session');
    await expect(page.getByText('No enrolled devices in this classroom.')).toBeHidden();
    await expect(page.getByLabel('Teacher access token')).toHaveValue('');
});

test('advances the device cursor and refresh returns to the first page', async ({ page }) => {
    await page.route('**/api/v1/classrooms/20/sessions/active', route => route.fulfill({ json: { id: '52' } }));
    const firstPage = Array.from({ length: 50 }, (_, index) => ({
        device_id: String(index + 1), student_id: '11', label: `Tablet ${index + 1}`, status: 'unseen',
    }));
    await page.route('**/api/v1/classrooms/20/sessions/52/device-presence', route => route.fulfill({ json: firstPage }));
    await page.route('**/api/v1/classrooms/20/sessions/52/device-presence?after=50', route => route.fulfill({
        json: [{ device_id: '51', student_id: '11', label: 'Tablet 51', status: 'unseen' }],
    }));
    await page.goto('/');
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    await expect(page.getByText('0 online of 50 shown')).toBeVisible();
    await page.getByRole('button', { name: 'Next page' }).click();
    await expect(page.getByText('Tablet 51', { exact: true })).toBeVisible();
    await expect(page.getByText('Tablet 1', { exact: true })).toBeHidden();
    await page.getByRole('button', { name: 'Refresh status' }).click();
    await expect(page.getByText('Tablet 1', { exact: true })).toBeVisible();
});

test('only requests thumbnails when enabled and removes them when the class ends', async ({ page }, info) => {
    const path = '/api/v1/classrooms/20/sessions/52/device-presence';
    const device = { device_id: '1', student_id: '11', label: 'Lab tablet', status: 'online' };
    const second = { device_id: '2', student_id: '12', label: 'Second tablet', status: 'unseen' };
    await page.route('**/api/v1/classrooms/20/sessions/active', route => route.fulfill({ json: { id: '52' } }));
    await page.route(`**${path}`, route => route.fulfill({ json: [device] }));
    let previewRequests = 0;
    let active = true;
    await page.goto('/');
    const thumbnail = await page.evaluate(() => {
        const canvas = document.createElement('canvas');
        canvas.width = 320;
        canvas.height = 180;
        const ctx = canvas.getContext('2d')!;
        ctx.fillStyle = '#2563eb';
        ctx.fillRect(0, 0, 320, 180);
        return canvas.toDataURL('image/jpeg').split(',')[1];
    });
    await page.route(`**${path}?previews=true`, route => {
        previewRequests++;
        return route.fulfill(active
            ? { json: [{ ...device, thumbnail_jpeg: thumbnail }, second] }
            : { status: 404, json: { error: {} } });
    });
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    await expect(page.getByText('Lab tablet')).toBeVisible();
    expect(previewRequests).toBe(0);
    await page.getByRole('button', { name: 'Show thumbnails' }).click();
    const preview = page.getByRole('img', { name: 'Shared screen preview from Lab tablet' });
    await expect(preview).toBeVisible();
    await expect(preview).toHaveJSProperty('naturalWidth', 320);
    const empty = page.getByText('No preview shared');
    expect((await empty.boundingBox())?.width).toBeCloseTo((await preview.boundingBox())!.width, 0);
    await page.screenshot({ path: info.outputPath('teacher-thumbnail.png') });
    await page.setViewportSize({ width: 390, height: 820 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
    await page.screenshot({ path: info.outputPath('teacher-thumbnail-portrait.png') });
    active = false;
    await expect(page.getByRole('alert')).toContainText('no active session', { timeout: 8_000 });
    await expect(preview).toBeHidden();
});

test('requests a selected device and closes the selection after an invalid media response', async ({ page }, info) => {
    const root = '/api/v1/classrooms/20/sessions';
    await page.route(`**${root}/active`, route => route.fulfill({ json: { id: '52' } }));
    await page.route(`**${root}/52/device-presence`, route => route.fulfill({
        json: [{ device_id: '6', student_id: '11', label: 'Lab tablet', status: 'online', live_view_available: true }],
    }));
    let released = false;
    await page.route(`**${root}/52/live-view/6`, route => {
        if (route.request().method() === 'DELETE') {
            released = route.request().headers()['x-live-view'] === 'test-selected-room';
            return route.fulfill({ status: 204 });
        }
        expect(route.request().method()).toBe('POST');
        return route.fulfill({ json: { id: 'test-selected-room', server_url: 'ws://untrusted.invalid', token: 'synthetic-room-token' } });
    });
    await page.goto('/');
    await page.getByLabel('Classroom ID').fill('20');
    await page.getByLabel('Teacher access token').fill('synthetic-teacher-fixture');
    await page.getByRole('button', { name: 'Load device status' }).click();
    await page.getByRole('button', { name: 'Request live view of Lab tablet' }).click();
    await expect(page.getByText('Live view could not connect.')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Live view of Lab tablet' })).toBeFocused();
    await expect.poll(() => released).toBe(true);
    await page.screenshot({ path: info.outputPath('selected-live-view-error.png') });
    await page.getByRole('button', { name: 'Close live view' }).click();
    await expect(page.getByRole('region', { name: 'Live view of Lab tablet' })).toBeHidden();
    await expect(page.getByRole('button', { name: 'Request live view of Lab tablet' })).toBeFocused();
});
