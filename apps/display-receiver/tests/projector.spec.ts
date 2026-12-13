import { expect, test } from '@playwright/test';

test('projector form fits landscape and portrait and supports keyboard navigation', async ({ page }, info) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/');
    await expect(page.getByRole('heading', { name: 'Classroom projector' })).toBeVisible();
    await expect(page.getByRole('status')).toContainText('Ready to connect');
    await expect(page.getByLabel('Shared screen')).toBeHidden();
    await page.keyboard.press('Tab');
    await expect(page.getByLabel('Local media address')).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(page.getByLabel('Display token')).toBeFocused();
    await expect(page.getByLabel('Display token')).toHaveAttribute('type', 'password');
    await page.screenshot({ path: info.outputPath('projector-landscape.png') });

    await page.setViewportSize({ width: 600, height: 960 });
    await expect(page.getByRole('button', { name: 'Connect display' })).toBeVisible();
    const width = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(width).toBe(600);
    await page.screenshot({ path: info.outputPath('projector-portrait.png') });
});

test('rejects insecure media addresses and recovers after a connection failure', async ({ page }, info) => {
    await page.goto('/');
    await page.getByLabel('Local media address').fill('ws://127.0.0.1:1');
    await page.getByLabel('Display token').fill('synthetic-display-fixture');
    await page.getByRole('button', { name: 'Connect display' }).click();
    await expect(page.getByRole('alert')).toContainText('WSS origin');
    await expect(page.getByRole('status')).toContainText('Ready to connect');

    await page.getByLabel('Local media address').fill('wss://127.0.0.1:1');
    await page.getByRole('button', { name: 'Connect display' }).click();
    await expect(page.getByRole('status')).toContainText('Could not connect', { timeout: 15_000 });
    await expect(page.getByLabel('Display token')).toHaveValue('');
    await expect(page.getByRole('button', { name: 'Connect display' })).toBeEnabled();
    await expect(page.getByLabel('Shared screen')).toBeHidden();
    await page.screenshot({ path: info.outputPath('projector-error.png') });
});
