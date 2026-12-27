/**
 * The brand theme in a real browser (R76). jsdom can't resolve
 * `light-dark()` or load a font, so Daylight and Manrope are checked
 * here, in Edge, against the production build.
 */
import { DAYLIGHT, expect, test, type Locator, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';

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

for (const windows of ['light', 'dark'] as const) {
  for (const stored of ['system', 'light', 'dark']) {
    test(`R108: Daylight when Windows is ${windows} and the stored choice is ${stored}`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: windows });
      await open(page, stored);
      await expect.poll(() => background(page)).toBe(DAYLIGHT);
      await expectAllHandled(page);
    });
  }
}

test('R108: fields, secondary buttons and chips have their fills', async ({ page }) => {
  const WHITE = 'rgb(255, 255, 255)';
  const BLUE = 'rgb(31, 95, 191)';
  const BORDER = 'rgb(157, 183, 222)';
  const look = (l: Locator): Promise<{ fill: string; border: string; text: string }> =>
    l.evaluate((e) => {
      const s = getComputedStyle(e);
      return { fill: s.backgroundColor, border: s.borderTopColor, text: s.color };
    });
  await open(page, 'system');
  for (const quiet of [page.getByLabel('New API key'), page.getByLabel(/^Follow up after/), page.getByRole('button', { name: 'Run setup again' })]) {
    expect(await look(quiet)).toMatchObject({ fill: WHITE, border: BORDER });
  }
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Pipeline' }).click();
  expect(await look(page.getByRole('searchbox', { name: 'Search' }))).toMatchObject({ fill: WHITE, border: BORDER });
  const chips = page.getByRole('group', { name: 'Show' });
  expect(await look(chips.getByRole('button', { name: /^Lead/ }))).toMatchObject({ fill: WHITE, border: BORDER });
  expect(await look(chips.getByRole('button', { name: /^All/ }))).toEqual({ fill: BLUE, border: BLUE, text: WHITE });
  await expectAllHandled(page);
});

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
