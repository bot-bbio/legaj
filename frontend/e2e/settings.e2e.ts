import { expect, test } from '@playwright/test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Settings at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R80: every section, with no overflow and no side panel', async ({ page }) => {
        await installFakeBackend(page, baseData(3));
        await page.goto('/');
        await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Settings' }).click();
        await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible();
        for (const name of ['Models', 'Save folder']) {
          await expect(page.getByRole('heading', { level: 2, name })).toBeVisible();
        }
        await expect(page.getByText('C:\\Users\\alex\\Documents\\LeGaJ')).toBeVisible();

        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'settings', scheme);
        await expectAllHandled(page);
      });
    });
  }
}
