import { expect, test, type Page } from './test';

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

      for (const jobs of [60, 0]) {
        test(`R110: the two cards start at the same height, with ${jobs} jobs`, async ({ page }) => {
          await openHome(page, jobs);
          const today = await page.getByRole('region', { name: 'Needs you today' }).boundingBox();
          const recent = await page.getByRole('region', { name: 'Recently added' }).boundingBox();
          expect(today && recent && Math.abs(today.y - recent.y)).toBeLessThanOrEqual(0.5);
          expect(await horizontalOverflow(page)).toEqual([]);
          expect(await sideColumns(page)).toEqual([]);
          if (jobs === 0) {
            const fills = page.getByRole('region', { name: 'Your pipeline' }).locator('.fill');
            expect(await fills.evaluateAll((all) => all.map((f) => f.getBoundingClientRect().width))).toEqual([0, 0, 0, 0, 0]);
            await snapshot(page, 'home-no-jobs', scheme);
          }
          await expectAllHandled(page);
        });
      }
    });
  }
}

test.describe('Home with no jobs', () => {
  test.use({ viewport: VIEWPORTS[0] });

  test('R110: Paste a job opens Pipeline with the paste form', async ({ page }) => {
    await openHome(page, 0);
    await page.getByRole('button', { name: 'Paste a job' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Pipeline' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Add to pipeline' })).toBeVisible();
    await expectAllHandled(page);
  });
});

test("R110: a bar's track still shows while the pointer is on it", async ({ page }) => {
  await openHome(page, 0);
  const bar = page.getByRole('region', { name: 'Your pipeline' }).getByRole('button', { name: 'Lead 0' });
  await bar.hover();
  const fill = (e: Element): string => getComputedStyle(e).backgroundColor;
  expect(await bar.locator('.track').evaluate(fill)).not.toBe(await bar.evaluate(fill));
  await expectAllHandled(page);
});

test.describe('Home with setup left to do', () => {
  test.use({ viewport: VIEWPORTS[0] });

  test('R102: the setup checklist shows on Home, with no overflow, and on no other tab', async ({ page }) => {
    const data = baseData(60);
    data.onboarding.steps.push({ id: 'letter', done: false });
    await installFakeBackend(page, data);
    await page.goto('/');
    const checklist = page.getByRole('complementary', { name: 'Finish setting up' });
    await expect(checklist).toBeVisible();
    await expect(checklist.getByRole('button', { name: 'Choose your letter style' })).toBeVisible();
    expect(await horizontalOverflow(page)).toEqual([]);
    await snapshot(page, 'home-checklist', 'light');
    const nav = page.getByRole('navigation', { name: 'Main' });
    for (const tab of ['Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']) {
      await nav.getByRole('button', { name: tab }).click();
      await expect(nav.getByRole('button', { name: tab })).toHaveAttribute('aria-current', 'page');
      await expect(checklist).toHaveCount(0);
    }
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
