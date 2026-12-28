import { expect, test, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

async function openHelp(page: Page): Promise<void> {
  await installFakeBackend(page, baseData(3));
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Help' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Help' })).toBeVisible();
}

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Help at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R114: every topic fits the window, with no side panel', async ({ page }) => {
        await openHelp(page);
        const topics = page.getByRole('tablist', { name: 'Help topics' }).getByRole('tab');
        await expect(topics).toHaveCount(7);
        // The topics sit on one line.
        const tops = await topics.evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().top)));
        expect(new Set(tops).size).toBe(1);

        for (const topic of await topics.all()) {
          await topic.click();
          const name = (await topic.textContent()) ?? '';
          await expect(page.getByRole('tabpanel', { name })).toBeVisible();
          expect(await horizontalOverflow(page), name).toEqual([]);
          expect(await sideColumns(page), name).toEqual([]);
          expect(await unstyledFields(page), name).toEqual([]);
          await snapshot(page, `help-${name.toLowerCase().replaceAll(' ', '-')}`, scheme);
        }
        await expect(page.getByRole('button', { name: 'LinkedIn' })).toBeVisible();
        await expectAllHandled(page);
      });

      test('R115: each stage keeps to one line, with its own colour', async ({ page }) => {
        await openHelp(page);
        await page.getByRole('tab', { name: 'Stages' }).click();
        const rows = page.getByRole('tabpanel', { name: 'Stages' }).locator('tbody tr');
        await expect(rows).toHaveCount(8);
        const heights = await rows.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().height));
        expect(Math.max(...heights) - Math.min(...heights)).toBeLessThan(8);
        const dots = await rows.locator('th').evaluateAll((els) => els.map((el) => getComputedStyle(el, '::before').backgroundColor));
        expect(new Set(dots).size).toBe(8);
        expect(dots).not.toContain('rgba(0, 0, 0, 0)');
      });
    });
  }
}
