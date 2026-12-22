import { expect, test, type Page } from '@playwright/test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot } from './layout';

async function openHome(page: Page, rows: number): Promise<void> {
  await installFakeBackend(page, baseData(rows));
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1, name: "Let's get a job!" })).toBeVisible();
}

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Home at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R45: fits the window, with no side columns', async ({ page }) => {
        await openHome(page, 60);
        await expect(page.getByRole('region', { name: 'Your pipeline' })).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        await snapshot(page, 'home', scheme);
        await expectAllHandled(page);
      });
    });
  }
}

test.describe('Home with no jobs', () => {
  test.use({ viewport: VIEWPORTS[0] });

  test('R45: points to the clipper', async ({ page }) => {
    await openHome(page, 0);
    await expect(page.getByRole('region', { name: 'No jobs yet' })).toBeVisible();
    expect(await horizontalOverflow(page)).toEqual([]);
    await expectAllHandled(page);
  });
});

test('R45: a stage bar opens Pipeline filtered to its stage', async ({ page }) => {
  await openHome(page, 60);
  const bar = page.getByRole('region', { name: 'Your pipeline' }).getByRole('button', { name: /^Applied \d+$/ });
  const count = Number((await bar.getAttribute('aria-label'))?.split(' ')[1]);
  await bar.click();
  await expect(page.getByRole('heading', { level: 1, name: 'Pipeline' })).toBeVisible();
  await expect(page.getByText(`${count} of 60 shown`)).toBeVisible();
  await expectAllHandled(page);
});
