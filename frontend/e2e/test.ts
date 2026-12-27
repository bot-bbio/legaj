/**
 * Playwright's test, with Night for the dark runs. LeGaJ shows Daylight only
 * until 3.1 (D120), whatever Windows says, but Night's colours stay in
 * style.css. So a run with `colorScheme: 'dark'` turns them on from outside
 * the app, and proves afterwards that the page really was Night: otherwise it
 * would quietly be a second Daylight run.
 */
import { expect, test as base } from '@playwright/test';

export { expect };
export type { Locator, Page } from '@playwright/test';

export const DAYLIGHT = 'rgb(228, 237, 251)';
export const NIGHT = 'rgb(21, 25, 31)';

export const test = base.extend({
  page: async ({ page, colorScheme }, use, testInfo) => {
    if (colorScheme === 'dark') {
      // Through the app's own Night rule: the build turns light-dark() into
      // variables that only style.css's data-theme rules switch, so setting
      // color-scheme alone would change nothing.
      await page.addInitScript(() => {
        const night = (): void => {
          const root = document.documentElement;
          if (root instanceof HTMLElement && root.dataset['theme'] !== 'dark') root.dataset['theme'] = 'dark';
        };
        new MutationObserver(night).observe(document, { attributes: true, attributeFilter: ['data-theme'], childList: true, subtree: true });
        night();
      });
    }
    await use(page);
    if (testInfo.status !== testInfo.expectedStatus) return;
    const shown = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(shown, `a ${colorScheme ?? 'light'} run shows its own colours`).toBe(colorScheme === 'dark' ? NIGHT : DAYLIGHT);
  },
});
