import { expect, test, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

/** The Files tab over a save folder holding every fixture job's letter. */
async function openFiles(page: Page): Promise<void> {
  await installFakeBackend(page, baseData(60));
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Files' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Files' })).toBeVisible();
}

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Files at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R58: the details pane takes ~45% of the width, beside the list, with no overflow', async ({ page }) => {
        await openFiles(page);
        const table = page.getByRole('table', { name: 'Files' });
        const first = table.getByRole('row').nth(1);
        // The Name cell: the Job cell's link would open the job page.
        await first.getByRole('cell').first().click();
        const details = page.getByRole('region', { name: 'File details' });
        await expect(details.getByRole('heading', { level: 2 })).toBeVisible();
        await expect(details.getByRole('button', { name: 'Show in Explorer' })).toBeVisible();

        const [pane, split] = await Promise.all([details.boundingBox(), details.locator('..').boundingBox()]);
        if (!pane || !split) throw new Error('the Files split is not laid out');
        const share = pane.width / split.width;
        expect(share).toBeGreaterThan(0.4);
        expect(share).toBeLessThan(0.47);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'files', scheme);
        await expectAllHandled(page);
      });

      test('R101: Change folder… opens the picker above the list, with no overflow', async ({ page }) => {
        await openFiles(page);
        await page.getByRole('button', { name: 'Change folder…' }).click();
        const picker = page.getByRole('region', { name: 'Change the save folder' });
        await expect(picker.getByText('D:\\Job Hunt\\LeGaJ')).toBeVisible();
        await expect(picker.getByRole('button', { name: 'Move LeGaJ’s files here' })).toBeVisible();
        await expect(page.getByRole('button', { name: 'C:\\Users\\alex\\Documents\\LeGaJ' })).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'files-change-folder', scheme);
        await expectAllHandled(page);
      });
    });
  }
}
