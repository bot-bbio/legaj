/**
 * The top tab bar in a real browser (R44, R109, R70): the current tab is
 * marked only by white text and an amber underline of at most 3 px that
 * floats under the word, with no background box, border or separator.
 * Choosing a tab moves no other tab, and there's no sidebar.
 */
import { expect, test, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, sideColumns, snapshot } from './layout';

interface TabStyle {
  name: string;
  current: boolean;
  color: string;
  background: string;
  borders: string[];
  shadow: string;
  line: string;
  thickness: string;
  lineColor: string;
  pseudo: string[];
}

/**
 * The tabs' computed styles once their colour transitions (120 ms) have
 * ended: read right after a click, a fast runner sees the new tab mid-fade.
 * A transition that's cancelled counts as ended.
 */
async function tabStyles(page: Page): Promise<TabStyle[]> {
  const nav = page.getByRole('navigation', { name: 'Main' });
  await nav.evaluate((el) =>
    Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished.then(() => undefined, () => undefined))),
  );
  return nav
    .getByRole('button')
    .evaluateAll((buttons) =>
      buttons.map((b) => {
        const s = getComputedStyle(b);
        const li = b.parentElement ? getComputedStyle(b.parentElement) : s;
        return {
          name: b.textContent?.trim() ?? '',
          current: b.getAttribute('aria-current') === 'page',
          color: s.color,
          background: s.backgroundColor,
          borders: [s.borderTopWidth, s.borderRightWidth, s.borderBottomWidth, s.borderLeftWidth, li.borderLeftWidth, li.borderRightWidth],
          shadow: s.boxShadow,
          line: s.textDecorationLine,
          thickness: s.textDecorationThickness,
          lineColor: s.textDecorationColor,
          pseudo: [
            getComputedStyle(b, '::before').content,
            getComputedStyle(b, '::after').content,
            b.parentElement ? getComputedStyle(b.parentElement, '::before').content : 'none',
            b.parentElement ? getComputedStyle(b.parentElement, '::after').content : 'none',
          ],
        };
      }),
    );
}

const WHITE = 'rgb(255, 255, 255)';
const AMBER = 'rgb(255, 180, 58)';

function expectMarkedOnly(styles: TabStyle[], current: string): void {
  expect(styles.map((s) => s.name)).toEqual(['Home', 'Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']);
  for (const s of styles) {
    expect(s.background, `${s.name} background`).toBe('rgba(0, 0, 0, 0)');
    expect(s.borders, `${s.name} borders`).toEqual(['0px', '0px', '0px', '0px', '0px', '0px']);
    expect(s.shadow, `${s.name} shadow`).toBe('none');
    expect(s.pseudo, `${s.name} separators`).toEqual(['none', 'none', 'none', 'none']);
    if (s.current) {
      expect(s.color).toBe(WHITE);
      expect(s.line).toContain('underline');
      expect(Number.parseFloat(s.thickness)).toBeGreaterThan(0);
      expect(Number.parseFloat(s.thickness)).toBeLessThanOrEqual(3);
      expect(s.lineColor).toBe(AMBER);
    } else {
      expect(s.color, `${s.name} colour`).not.toBe(WHITE);
      expect(s.line, `${s.name} underline`).not.toContain('underline');
    }
  }
  expect(styles.filter((s) => s.current).map((s) => s.name)).toEqual([current]);
}

for (const scheme of SCHEMES) {
  test.describe(scheme, () => {
    test.use({ colorScheme: scheme });

    test(`R109: the current tab is marked only by white text and an amber underline that floats (${scheme})`, async ({ page }) => {
      await installFakeBackend(page, baseData(5));
      await page.goto('/');
      await expect(page.getByRole('heading', { level: 1, name: "Let's get a job!" })).toBeVisible();
      expectMarkedOnly(await tabStyles(page), 'Home');
      const nav = page.getByRole('navigation', { name: 'Main' });
      await nav.getByRole('button', { name: 'Pipeline' }).click();
      await expect(page.getByRole('heading', { level: 1, name: 'Pipeline' })).toBeVisible();
      expectMarkedOnly(await tabStyles(page), 'Pipeline');

      // It floats: clear of the letters above and of the bar's edge below.
      const gap = await nav.getByRole('button', { name: 'Pipeline' }).evaluate((b) => {
        const probe = document.createElement('span');
        probe.style.display = 'inline-block';
        b.append(probe);
        const baseline = probe.getBoundingClientRect().bottom;
        probe.remove();
        const s = getComputedStyle(b);
        const top = baseline + Number.parseFloat(s.textUnderlineOffset);
        const bar = b.closest('header')?.getBoundingClientRect().bottom ?? 0;
        return { above: top - baseline, below: bar - top - Number.parseFloat(s.textDecorationThickness) };
      });
      expect(gap.above).toBeGreaterThanOrEqual(5);
      expect(gap.below).toBeGreaterThanOrEqual(6);
      await snapshot(page, 'topbar', scheme);
      await expectAllHandled(page);
    });
  });
}

test('R109: choosing a tab moves no other tab', async ({ page }) => {
  await installFakeBackend(page, baseData(5));
  await page.goto('/');
  const tabs = page.getByRole('navigation', { name: 'Main' }).getByRole('button');
  await expect(tabs).toHaveCount(7);
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  const lefts = (): Promise<number[]> => tabs.evaluateAll((all) => all.map((b) => b.getBoundingClientRect().left));
  const before = await lefts();
  for (const tab of await tabs.all()) {
    await tab.click();
    await expect(tab).toHaveAttribute('aria-current', 'page');
    (await lefts()).forEach((x, i) => expect(Math.abs(x - (before[i] ?? -99)), `tab ${i}`).toBeLessThanOrEqual(0.5));
  }
});

test('R109: the focus ring shows on the bar', async ({ page }) => {
  await installFakeBackend(page, baseData(5));
  await page.goto('/');
  const home = page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Home' });
  await expect(home).toBeVisible();
  await page.keyboard.press('Tab');
  await expect(home).toBeFocused();
  const ring = await home.evaluate((b) => {
    const s = getComputedStyle(b);
    return { style: s.outlineStyle, color: s.outlineColor, width: Number.parseFloat(s.outlineWidth) };
  });
  expect(ring.style).toBe('solid');
  expect(ring.color).toBe(WHITE);
  expect(ring.width).toBeGreaterThanOrEqual(2);
});

test('R44: the bar runs across the top; there is no sidebar', async ({ page }) => {
  await installFakeBackend(page, baseData(5));
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1, name: "Let's get a job!" })).toBeVisible();
  const bar = await page.getByRole('banner').boundingBox();
  const main = await page.getByRole('main').boundingBox();
  const width = page.viewportSize()?.width ?? 0;
  expect(bar && main).toBeTruthy();
  if (bar && main) {
    expect(bar.x).toBeLessThanOrEqual(1);
    expect(bar.width).toBeGreaterThanOrEqual(width - 1);
    expect(main.y).toBeGreaterThanOrEqual(bar.y + bar.height - 1);
    expect(main.width).toBeGreaterThanOrEqual(width - 1);
  }
  expect(await page.getByRole('navigation').count()).toBe(1);
  expect(await sideColumns(page)).toEqual([]);
  await expectAllHandled(page);
});
