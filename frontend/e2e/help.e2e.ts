import { expect, test, type Page } from '@playwright/test';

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

      test('R75: every section opens, with no overflow and no side panel', async ({ page }) => {
        await openHelp(page);
        const summaries = page.locator('details > summary');
        await expect(summaries).toHaveCount(8);
        // Getting started is open already; open the rest.
        for (const s of await summaries.all()) {
          const open = await s.evaluate((el) => el.parentElement instanceof HTMLDetailsElement && el.parentElement.open);
          if (!open) await s.click();
        }
        await expect(page.locator('details:not([open])')).toHaveCount(0);
        await expect(page.getByRole('button', { name: 'bot-bbio' })).toBeVisible();

        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'help', scheme);
        await expectAllHandled(page);
      });
    });
  }
}
