/**
 * The brand theme in a real browser (R76). jsdom can't resolve
 * `light-dark()` or load a font, so the modes and Manrope are checked
 * here, in Edge, against the production build.
 */
import { expect, test, type Page } from '@playwright/test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';

const LIGHT_BG = 'rgb(247, 248, 250)';
const NIGHT = 'rgb(21, 25, 31)';

async function open(page: Page, appearance: string): Promise<void> {
  const data = baseData(5);
  data.settings.settings.appearance = appearance;
  await installFakeBackend(page, data);
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Settings' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible();
}

const background = (page: Page): Promise<string> =>
  page.evaluate(() => getComputedStyle(document.body).backgroundColor);

for (const [scheme, want] of [
  ['light', LIGHT_BG],
  ['dark', NIGHT],
] as const) {
  test(`R76: System follows Windows (${scheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, 'system');
    await expect.poll(() => background(page)).toBe(want);
    await expectAllHandled(page);
  });
}

for (const [appearance, scheme, want] of [
  ['dark', 'light', NIGHT],
  ['light', 'dark', LIGHT_BG],
] as const) {
  test(`R76: ${appearance} holds when Windows is ${scheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, appearance);
    await expect.poll(() => background(page)).toBe(want);
    await expect(page.getByRole('radio', { name: appearance === 'dark' ? 'Dark' : 'Light' })).toBeChecked();
    await expectAllHandled(page);
  });
}

test('R76: headings and the wordmark are Manrope ExtraBold, from the bundled font', async ({ page }) => {
  await open(page, 'system');
  const loaded = await page.evaluate(async () => {
    await document.fonts.ready;
    return [...document.fonts].some((f) => f.family.replace(/["']/g, '') === 'Manrope' && f.status === 'loaded');
  });
  expect(loaded).toBe(true);
  for (const el of [page.getByRole('heading', { level: 1, name: 'Settings' }), page.locator('.wordmark').first()]) {
    const style = await el.evaluate((e) => {
      const s = getComputedStyle(e);
      return { family: s.fontFamily, weight: s.fontWeight };
    });
    expect(style.family).toMatch(/^"?Manrope"?,/);
    expect(style.weight).toBe('800');
  }
  const text = await page.locator('main p').first().evaluate((e) => getComputedStyle(e).fontFamily);
  expect(text).toMatch(/^"?Segoe UI"?,/);
  await expectAllHandled(page);
});
