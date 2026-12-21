/**
 * Pipeline layout in a real browser (R46, R50, R70).
 *
 * Item 5 proves the harness on the V2 bugs the user hit. Each V2 test opens
 * the screen, asserts that the check reports that very bug, and that every
 * backend call was handled. A broken setup (a renamed button, an unhandled
 * call, a missing table) therefore fails the run, where an expected failure
 * (`test.fail`) would have passed it (gate V3-1 CR1, F3). The checks' own
 * correctness is shown in layout-checks.e2e.ts, and a screen V2 gets right is
 * the control. Items 25 (R46) and 30 (R50) fix the bugs: they turn these
 * assertions into `toEqual([])` and widen the matrix to every viewport and
 * scheme.
 */
import { expect, test, type Page } from '@playwright/test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, headerMisalignment, horizontalOverflow, sideColumns, snapshot } from './layout';

async function openSection(page: Page, section: 'Pipeline' | 'Profile'): Promise<void> {
  await installFakeBackend(page, baseData(60));
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: section }).click();
  await expect(page.getByRole('heading', { level: 1, name: section })).toBeVisible();
}

async function openPipeline(page: Page): Promise<void> {
  await openSection(page, 'Pipeline');
  await expect(page.getByRole('table', { name: 'Applications' })).toBeVisible();
}

for (const viewport of [VIEWPORTS[0], VIEWPORTS[2]]) {
  test.describe(`V2 regressions at ${viewport.width}×${viewport.height} (item 25 fixes them)`, () => {
    test.use({ viewport });

    test("R46, V2 bug: the table scrolls sideways (the row links don't fit their 18rem column)", async ({ page }) => {
      await openPipeline(page);
      expect(await horizontalOverflow(page)).not.toEqual([]);
      await expectAllHandled(page);
    });

    test("R46, V2 bug: headers drift from their columns after scrolling right (C52)", async ({ page }) => {
      await openPipeline(page);
      const problems = await headerMisalignment(page, 'Applications');
      expect(problems).not.toEqual([]);
      // Real misalignments only: not "no table" or a header/cell count mismatch.
      for (const p of problems) expect(p).toContain(': header ');
      await expectAllHandled(page);
    });
  });
}

test.describe('V2 Review side panel (item 30 removes it)', () => {
  test.use({ viewport: VIEWPORTS[1] });

  test('R50, V2 bug: Review opens as a 20–26rem column beside the table', async ({ page }) => {
    await openPipeline(page);
    await page.getByRole('button', { name: 'Review', exact: true }).click();
    await expect(page.getByRole('complementary', { name: 'Review' })).toBeVisible();
    const problems = await sideColumns(page);
    expect(problems.some((p) => p.startsWith('"Review" '))).toBe(true);
    await expectAllHandled(page);
  });
});

test.describe('control: a screen V2 gets right', () => {
  test.use({ viewport: VIEWPORTS[0] });

  test('Profile at 1280×720', async ({ page }) => {
    await openSection(page, 'Profile');
    expect(await horizontalOverflow(page)).toEqual([]);
    expect(await sideColumns(page)).toEqual([]);
    await expectAllHandled(page);
  });
});

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`screenshot ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });
      test('Pipeline', async ({ page }) => {
        await openPipeline(page);
        await snapshot(page, 'pipeline', scheme);
        await expectAllHandled(page);
      });
    });
  }
}
