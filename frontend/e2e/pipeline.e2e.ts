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
import { SCHEMES, VIEWPORTS, cellOverflow, headerMisalignment, horizontalOverflow, sideColumns, snapshot } from './layout';

async function openSection(page: Page, section: 'Pipeline' | 'Profile', rows = 60): Promise<void> {
  await installFakeBackend(page, baseData(rows));
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: section }).click();
  await expect(page.getByRole('heading', { level: 1, name: section })).toBeVisible();
}

async function openPipeline(page: Page, rows = 60): Promise<void> {
  await openSection(page, 'Pipeline', rows);
  await expect(page.getByRole('table', { name: 'Applications' })).toBeVisible();
}

const COLUMNS = ['Company', 'Role', 'Location', 'Stage', 'Added', 'Notes', 'Actions'];

async function headers(page: Page): Promise<string[]> {
  const texts = await page.getByRole('table', { name: 'Applications' }).getByRole('columnheader').allInnerTexts();
  return texts.map((t) => t.trim()).filter((t) => t !== '');
}

// Item 5 recorded V2's table scrolling sideways and its headers drifting;
// item 25 fixes both (R46).
for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`R46 at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R46: 1,000 rows fit the window, each header over its column', async ({ page }) => {
        await openPipeline(page, 1000);
        expect(await headers(page)).toEqual(COLUMNS);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await headerMisalignment(page, 'Applications')).toEqual([]);
        expect(await cellOverflow(page, 'Applications')).toEqual([]);
        await expectAllHandled(page);
      });
    });
  }
}

for (const [width, hidden] of [
  [1180, ['Notes']],
  [1000, ['Notes', 'Location']],
] as const) {
  test.describe(`R46 at ${width}px wide`, () => {
    test.use({ viewport: { width, height: 720 } });

    test(`R46: ${hidden.join(' then ')} hide, and nothing scrolls sideways`, async ({ page }) => {
      await openPipeline(page, 1000);
      expect(await headers(page)).toEqual(COLUMNS.filter((c) => !(hidden as readonly string[]).includes(c)));
      expect(await horizontalOverflow(page)).toEqual([]);
      expect(await headerMisalignment(page, 'Applications')).toEqual([]);
      expect(await cellOverflow(page, 'Applications')).toEqual([]);
      await expectAllHandled(page);
    });
  });
}

test.describe('R46 the row actions', () => {
  test.use({ viewport: VIEWPORTS[0] });

  test("R46: a row's ⋯ panel opens over the table, inside the window", async ({ page }) => {
    await openPipeline(page, 1000);
    await page.getByRole('button', { name: /^Actions for / }).first().click();
    const panel = page.getByRole('group', { name: /^Actions for / });
    await expect(panel).toBeVisible();
    const box = await panel.boundingBox();
    expect(box && box.x >= 0 && box.x + box.width <= VIEWPORTS[0].width).toBe(true);
    // On top of the rows below it, and cut by no scroll box: each edge of
    // the panel is the panel itself to the pointer.
    const covered = await panel.evaluate((el) => {
      const r = el.getBoundingClientRect();
      const points: [string, number, number][] = [
        ['top', r.left + r.width / 2, r.top + 3],
        ['bottom', r.left + r.width / 2, r.bottom - 3],
        ['left', r.left + 3, r.top + r.height / 2],
        ['right', r.right - 3, r.top + r.height / 2],
      ];
      return points
        .filter(([, x, y]) => {
          const hit = document.elementFromPoint(x, y);
          return hit === null || !el.contains(hit);
        })
        .map(([edge]) => edge);
    });
    expect(covered).toEqual([]);
    expect(await horizontalOverflow(page)).toEqual([]);
    await page.keyboard.press('Escape');
    await expect(panel).toBeHidden();
    await expectAllHandled(page);
  });
});

for (const width of [1280, 1000]) {
  test.describe(`R53 the bulk bar at ${width}px wide`, () => {
    test.use({ viewport: { width, height: 720 } });

    test('R53: with every row selected, the bar fits the window and shows each action', async ({ page }) => {
      await openPipeline(page, 1000);
      await page.getByRole('checkbox', { name: 'Select all shown' }).check();
      const bar = page.getByRole('toolbar', { name: 'Selected applications' });
      await expect(bar.getByText('1000 selected')).toBeVisible();
      for (const name of ['Move', 'Generate letters', /^Approve all \(\d+\)$/, 'Open postings', 'Delete']) {
        await expect(bar.getByRole('button', { name, exact: true })).toBeVisible();
      }
      await bar.getByRole('button', { name: 'Open postings', exact: true }).click();
      await expect(page.getByRole('group', { name: 'Open postings' })).toContainText('Open 1000 postings in your browser?');
      expect(await horizontalOverflow(page)).toEqual([]);
      expect(await headerMisalignment(page, 'Applications')).toEqual([]);
      await page.getByRole('group', { name: 'Open postings' }).getByRole('button', { name: 'Cancel' }).click();
      await expectAllHandled(page);
    });
  });
}

test.describe('R76 the stage control', () => {
  test.use({ viewport: VIEWPORTS[2] });

  test("R76: each row's stage control wears its stage's brand fill", async ({ page }) => {
    await openPipeline(page, 60);
    const found = await page.evaluate(() => {
      const probe = document.createElement('span');
      document.body.append(probe);
      const stages = new Set<string>();
      const wrong: string[] = [];
      for (const sel of Array.from(document.querySelectorAll('select[aria-label^="Stage for "]'))) {
        if (!(sel instanceof HTMLSelectElement) || !sel.parentElement) continue;
        stages.add(sel.value);
        probe.style.background = `var(--stage-${sel.value})`;
        const want = getComputedStyle(probe).backgroundColor;
        const got = getComputedStyle(sel.parentElement, '::before').backgroundColor;
        if (want === 'rgba(0, 0, 0, 0)' || got !== want) wrong.push(`${sel.value}: ${got}, want ${want}`);
      }
      probe.remove();
      return { stages: [...stages].sort(), wrong };
    });
    expect(found.stages).toEqual(['applied', 'ghosted', 'interviewing', 'lead', 'offer', 'ready', 'rejected', 'withdrawn']);
    expect(found.wrong).toEqual([]);
    await expectAllHandled(page);
  });
});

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
