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
import { expect, test, type Locator, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import {
  SCHEMES,
  VIEWPORTS,
  cellOverflow,
  headerMisalignment,
  horizontalOverflow,
  sideColumns,
  snapshot,
  unstyledFields,
} from './layout';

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

      test('R111: a sort by keyboard goes to the top, and each header stays over its column', async ({ page }) => {
        await openPipeline(page, 1000);
        const table = page.getByRole('table', { name: 'Applications' });
        const viewport = page.getByTestId('virtual-viewport');
        const firstCompany = table.getByRole('row').nth(1).locator('[data-field="company"]');
        for (const name of ['Company', 'Role', 'Location', 'Stage', 'Added']) {
          await viewport.evaluate((el) => el.scrollTo(0, 9000));
          const button = table.getByRole('columnheader', { name }).getByRole('button', { name });
          await button.focus();
          await page.keyboard.press('Enter');
          const first = name === 'Added' ? 'descending' : 'ascending';
          await expect(table.getByRole('columnheader', { name })).toHaveAttribute('aria-sort', first);
          await expect(table.locator('[aria-sort]')).toHaveCount(1);
          await expect(button).toBeFocused();
          expect(await viewport.evaluate((el) => el.scrollTop)).toBe(0);
          expect(await headerMisalignment(page, 'Applications'), name).toEqual([]);
          expect(await horizontalOverflow(page), name).toEqual([]);
          if (name === 'Company') await snapshot(page, 'pipeline-sorted', scheme);
        }
        // A to Z starts at a real company: blanks wait at the end.
        await table.getByRole('button', { name: 'Company', exact: true }).press('Enter');
        await expect(firstCompany).not.toHaveText('Needs company');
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
      // R99: Skip review sits in the bar too (off in the fixture).
      await expect(bar.getByRole('switch', { name: 'Skip review' })).not.toBeChecked();
      await bar.getByRole('button', { name: 'Open postings', exact: true }).click();
      await expect(page.getByRole('group', { name: 'Open postings' })).toContainText('Open 1000 postings in your browser?');
      expect(await horizontalOverflow(page)).toEqual([]);
      expect(await headerMisalignment(page, 'Applications')).toEqual([]);
      await page.getByRole('group', { name: 'Open postings' }).getByRole('button', { name: 'Cancel' }).click();
      await expectAllHandled(page);
    });
  });
}

test.describe('R47 and R50 the job page', () => {
  test.use({ viewport: VIEWPORTS[0] });

  // The second body row (fixture i = 1) has every field, notes included.
  const secondRow = (page: Page): Locator => page.getByRole('table', { name: 'Applications' }).getByRole('row').nth(2);

  for (const field of ['Company', 'Role', 'Location', 'Notes'] as const) {
    test(`R47: a real click on ${field} opens Details with ${field} focused`, async ({ page }) => {
      await openPipeline(page);
      await secondRow(page).locator(`[data-field="${field.toLowerCase()}"]`).click();
      await expect(page.getByRole('tab', { name: 'Details', selected: true })).toBeVisible();
      await expect(page.getByLabel(field, { exact: true })).toBeFocused();
      await expectAllHandled(page);
    });
  }

  test('R47: a real click on the checkbox or the stage control stays on the table', async ({ page }) => {
    await openPipeline(page);
    await secondRow(page).getByRole('checkbox').click();
    await secondRow(page).getByRole('combobox').selectOption('offer');
    await expect(page.getByRole('table', { name: 'Applications' })).toBeVisible();
    await expect(page.getByRole('tablist', { name: 'Job sections' })).toHaveCount(0);
    await expectAllHandled(page);
  });

  test('R50: every section fits 1280×720, with no side column, and Back returns to the table', async ({ page }) => {
    await openPipeline(page);
    // The first row has a draft waiting, so Letter shows the editor.
    await page.getByRole('table', { name: 'Applications' }).getByRole('row').nth(1).locator('[data-field="role"]').click();
    for (const name of ['Details', 'Letter', 'Answers', 'Interviews', 'Files']) {
      await page.getByRole('tab', { name }).click();
      await expect(page.getByRole('tabpanel', { name })).toBeVisible();
      expect(await horizontalOverflow(page), name).toEqual([]);
      expect(await sideColumns(page), name).toEqual([]);
      expect(await unstyledFields(page), name).toEqual([]);
      await snapshot(page, `job-${name.toLowerCase()}`, 'light');
    }
    await expect(page.getByRole('button', { name: 'Approve letter' })).toHaveCount(0);
    await page.getByRole('tab', { name: 'Letter' }).click();
    await expect(page.getByRole('button', { name: 'Approve letter' })).toBeVisible();
    await page.getByRole('button', { name: '← Back to Pipeline' }).click();
    await expect(page.getByRole('table', { name: 'Applications' })).toBeVisible();
    await expectAllHandled(page);
  });
});

// Every job section at every size and scheme, as every other screen is
// (R50, R70, G3-S2-4).
for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`R50 the job page at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R50: every section fits, with no side column and no bare field', async ({ page }) => {
        await openPipeline(page);
        await page.getByRole('table', { name: 'Applications' }).getByRole('row').nth(1).locator('[data-field="role"]').click();
        for (const name of ['Details', 'Letter', 'Answers', 'Interviews', 'Files']) {
          await page.getByRole('tab', { name }).click();
          await expect(page.getByRole('tabpanel', { name })).toBeVisible();
          expect(await horizontalOverflow(page), name).toEqual([]);
          expect(await sideColumns(page), name).toEqual([]);
          expect(await unstyledFields(page), name).toEqual([]);
          await snapshot(page, `job-${name.toLowerCase()}`, scheme);
        }
        await expectAllHandled(page);
      });

      test('R84: the Interviews section starts a follow-up, with its kind picker open', async ({ page }) => {
        await openPipeline(page);
        // The fourth body row (fixture i = 3) is at Interviewing, with a round coming up and one past.
        await page.getByRole('table', { name: 'Applications' }).getByRole('row').nth(4).locator('[data-field="role"]').click();
        await page.getByRole('tab', { name: 'Interviews' }).click();
        const followups = page.getByRole('tabpanel', { name: 'Interviews' }).getByRole('region', { name: 'Follow-ups' });
        const start = followups.getByRole('form', { name: 'Write a follow-up' });
        const round = start.getByRole('combobox', { name: 'Round' });
        await expect(round).toBeDisabled();
        await start.getByRole('combobox', { name: 'Kind' }).selectOption('thank_you');
        await expect(round.locator('option')).toHaveText(['No round', /^Video · /, /^Phone · /]);
        await round.selectOption({ index: 2 });
        await start.getByRole('button', { name: 'Write' }).click();

        const item = followups.getByRole('article', { name: /^Thank-you: / });
        const kind = item.getByRole('combobox', { name: 'Kind' });
        await expect(kind).toHaveValue('thank_you');
        await kind.selectOption('check_in');
        await expect(followups.getByRole('article', { name: /^Check-in: / }).getByRole('combobox', { name: 'Kind' })).toHaveValue(
          'check_in',
        );
        await expect(followups.getByRole('article')).toHaveCount(1);
        const message = followups.getByRole('textbox', { name: 'Message' });
        await expect(message).toBeVisible();
        await expect(start).toBeVisible();

        // Guide it (R87): the check-in's chips and the direction field, then one chip's rewrite.
        const guide = followups.getByRole('group', { name: 'Guide it' });
        await expect(guide.getByRole('button')).toHaveText([
          'Ask about the timeline',
          'Keep it short',
          'Restate my interest',
          'Rewrite',
        ]);
        await expect(guide.getByRole('textbox', { name: 'Your direction' })).toBeVisible();
        await guide.getByRole('button', { name: 'Keep it short' }).click();
        await expect(guide.getByRole('button', { name: 'Undo' })).toBeVisible();
        await expect(guide.getByText('Rewritten by gemini-2.5-flash.')).toBeVisible();
        await expect(message).toHaveValue(/^Hello,\nThanks again for your time\.\n/);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await followups.getByRole('combobox', { name: 'Kind' }).first().scrollIntoViewIfNeeded();
        await snapshot(page, 'job-interviews-followups', scheme);
        await guide.scrollIntoViewIfNeeded();
        await snapshot(page, 'job-interviews-followups-guide', scheme);
        await expectAllHandled(page);
      });
    });
  }
}

// The job page's questions to ask on a job with rounds (R85): the picker,
// the list and its buttons fit beside the job's rounds at every size and scheme.
for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`R85 the job page's questions at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R85: the Interviews section shows its questions to ask and the round picker', async ({ page }) => {
        await openPipeline(page);
        // The fourth body row (fixture i = 3) is at Interviewing, with a round coming up and one past.
        await page.getByRole('table', { name: 'Applications' }).getByRole('row').nth(4).locator('[data-field="role"]').click();
        await page.getByRole('tab', { name: 'Interviews' }).click();
        const section = page.getByRole('tabpanel', { name: 'Interviews' }).getByRole('region', { name: 'Questions to ask' });
        await expect(section.getByRole('listitem')).toHaveCount(10);
        const picker = section.getByRole('combobox', { name: 'Interview' });
        await expect(picker).toHaveValue('0');
        await expect(picker.locator('option')).toHaveText(['Any interview', /^Video · /, /^Phone · /]);
        await expect(section.getByRole('button', { name: 'Suggest questions again' })).toBeEnabled();
        await expect(section.getByRole('button', { name: 'Copy all' })).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await section.scrollIntoViewIfNeeded();
        await snapshot(page, 'job-interviews-questions', scheme);
        await expectAllHandled(page);
      });
    });
  }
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

test.describe("R52 review on the job page, V2's side panel gone", () => {
  test.use({ viewport: VIEWPORTS[1] });

  test('Pipeline has no Review panel; a draft opens full width on its Letter section', async ({ page }) => {
    await openPipeline(page);
    await expect(page.getByRole('button', { name: 'Review', exact: true })).toHaveCount(0);
    expect(await sideColumns(page)).toEqual([]);
    await page.getByRole('button', { name: 'Waiting for review' }).click();
    await page.getByRole('button', { name: /^Review for / }).first().click();
    const letter = page.getByRole('tabpanel', { name: 'Letter' });
    await expect(letter.getByText('Written by gemini-3.1-flash-lite.')).toBeVisible();
    await expect(letter.getByRole('button', { name: 'Approve & next' })).toBeVisible();
    expect(await horizontalOverflow(page)).toEqual([]);
    expect(await sideColumns(page)).toEqual([]);
    await snapshot(page, 'job-letter-next', 'light');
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
