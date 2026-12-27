/**
 * The top tab bar in a real browser (R44, R70): the current tab is marked
 * only by accent text and an underline of at most 3 px, with no background
 * box, border or separator, and there's no sidebar.
 */
import { expect, test, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, sideColumns } from './layout';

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

/** The accent colour as the browser resolves it in the current mode. */
const accent = (page: Page): Promise<string> =>
  page.evaluate(() => {
    const probe = document.createElement('span');
    probe.style.color = 'var(--accent)';
    document.body.append(probe);
    const c = getComputedStyle(probe).color;
    probe.remove();
    return c;
  });

function expectMarkedOnly(styles: TabStyle[], current: string, accentColor: string): void {
  expect(styles.map((s) => s.name)).toEqual(['Home', 'Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']);
  for (const s of styles) {
    expect(s.background, `${s.name} background`).toBe('rgba(0, 0, 0, 0)');
    expect(s.borders, `${s.name} borders`).toEqual(['0px', '0px', '0px', '0px', '0px', '0px']);
    expect(s.shadow, `${s.name} shadow`).toBe('none');
    expect(s.pseudo, `${s.name} separators`).toEqual(['none', 'none', 'none', 'none']);
    if (s.current) {
      expect(s.color).toBe(accentColor);
      expect(s.line).toContain('underline');
      expect(Number.parseFloat(s.thickness)).toBeGreaterThan(0);
      expect(Number.parseFloat(s.thickness)).toBeLessThanOrEqual(3);
      expect(s.lineColor).toBe(accentColor);
    } else {
      expect(s.color, `${s.name} colour`).not.toBe(accentColor);
      expect(s.line, `${s.name} underline`).not.toContain('underline');
    }
  }
  expect(styles.filter((s) => s.current).map((s) => s.name)).toEqual([current]);
}

for (const scheme of SCHEMES) {
  test.describe(scheme, () => {
  test.use({ colorScheme: scheme });
  test(`R44: the current tab is marked only by accent text and a thin underline (${scheme})`, async ({ page }) => {
    await installFakeBackend(page, baseData(5));
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: "Let's get a job!" })).toBeVisible();
    const accentColor = await accent(page);
    expectMarkedOnly(await tabStyles(page), 'Home', accentColor);

    await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Pipeline' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Pipeline' })).toBeVisible();
    expectMarkedOnly(await tabStyles(page), 'Pipeline', accentColor);
    await expectAllHandled(page);
  });
  });
}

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
