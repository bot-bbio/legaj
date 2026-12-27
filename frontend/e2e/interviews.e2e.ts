import { expect, test, type Page } from './test';

import type { DueView } from '../src/lib/api';
import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

/** Interviews with a nudge and a thank-you due, longest due first (D29). */
async function openInterviews(page: Page): Promise<void> {
  const data = baseData(60);
  const [first, second] = data.applications;
  if (!first || !second) throw new Error('fixture has too few applications');
  const due: DueView[] = [
    {
      kind: 'applied_nudge',
      appId: first.id,
      roundId: 0,
      company: first.company,
      role: first.role,
      interviewer: '',
      dueSince: '2026-11-02T09:00:00Z',
      daysSince: 9,
    },
    {
      kind: 'thank_you',
      appId: second.id,
      roundId: 4,
      company: second.company,
      role: second.role,
      interviewer: 'Grace Hopper',
      dueSince: '2026-11-09T16:00:00Z',
      daysSince: 1,
    },
  ];
  await installFakeBackend(page, { ...data, due });
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: /^Interviews/ }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Interviews' })).toBeVisible();
}

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Interviews at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R73: a follow-up draft opens in place, at the full width of the list', async ({ page }) => {
        await openInterviews(page);
        await page.getByRole('tab', { name: 'Follow-ups (2)' }).click();
        const panel = page.getByRole('tabpanel', { name: 'Follow-ups (2)' });
        const item = panel.getByRole('article').first();
        await item.getByRole('button', { name: 'Write' }).click();
        await expect(item.getByRole('textbox', { name: 'Message' })).toBeVisible();

        const [itemBox, panelBox] = await Promise.all([item.boundingBox(), panel.boundingBox()]);
        if (!itemBox || !panelBox) throw new Error('the list or its item is not laid out');
        expect(Math.abs(itemBox.width - panelBox.width)).toBeLessThanOrEqual(1);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'interviews-followups', scheme);
        await expectAllHandled(page);
      });

      test('R84: Follow-ups starts a follow-up for a chosen job, My mail app says where it is set, and Gmail names its account (R89)', async ({
        page,
      }) => {
        await openInterviews(page);
        await page.getByRole('tab', { name: 'Follow-ups (2)' }).click();
        const panel = page.getByRole('tabpanel', { name: 'Follow-ups (2)' });
        const sendWith = panel.getByRole('combobox', { name: /^Send with/ });
        await sendWith.selectOption('mailto');
        const note = panel.getByText('Opens your default mail app. To change it: Windows Settings › Apps › Default apps.');
        await expect(note).toBeVisible();
        await expect(sendWith).toHaveAccessibleDescription(/^Opens your default mail app\./);

        // The fourth fixture job (id 4) is at Interviewing, with a round coming up and one past.
        const start = panel.getByRole('form', { name: 'Write a follow-up' });
        const write = start.getByRole('button', { name: 'Write' });
        await expect(write).toBeDisabled();
        await start.getByRole('combobox', { name: 'Job' }).selectOption('4');
        await start.getByRole('combobox', { name: 'Kind' }).selectOption('thank_you');
        const round = start.getByRole('combobox', { name: 'Round' });
        await expect(round.locator('option')).toHaveText(['No round', /^Video · /, /^Phone · /]);
        await round.selectOption({ index: 2 });
        await write.click();

        const item = panel.getByRole('article', { name: /^Thank-you: Wide World/ });
        await expect(item.getByRole('textbox', { name: 'Message' })).toBeVisible();
        await expect(item.getByRole('button', { name: 'Open in your mail app' })).toBeVisible();
        await expect(panel.getByRole('article')).toHaveCount(3);
        // Open all due and the tab still count the due ones only.
        await expect(panel.getByRole('button', { name: 'Open all due (2)' })).toBeVisible();
        await expect(page.getByRole('tab', { name: 'Follow-ups (2)' })).toBeVisible();

        const [itemBox, panelBox] = await Promise.all([item.boundingBox(), panel.boundingBox()]);
        if (!itemBox || !panelBox) throw new Error('the list or its item is not laid out');
        expect(Math.abs(itemBox.width - panelBox.width)).toBeLessThanOrEqual(1);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await note.scrollIntoViewIfNeeded();
        await snapshot(page, 'interviews-followups-mail-app', scheme);
        await start.scrollIntoViewIfNeeded();
        await snapshot(page, 'interviews-followups-started', scheme);

        // With Gmail, the Gmail address names the account drafts open in (R89).
        await sendWith.selectOption('gmail');
        await expect(note).toBeHidden();
        const gmail = panel.getByRole('textbox', { name: 'Gmail address' });
        await expect(gmail).toBeEnabled();
        await expect(gmail).toHaveAccessibleDescription('Optional: the Gmail account drafts open in.');
        await gmail.fill('alex.rivera+jobs@gmail.com');
        await gmail.blur();
        await expect(item.getByRole('button', { name: 'Open in Gmail' })).toBeVisible();
        await expect(gmail).toHaveValue('alex.rivera+jobs@gmail.com');
        // The button names the account the fake reports (R107), wrapped inside its item.
        const open = item.getByRole('button', { name: 'Open in Gmail as alex.rivera.job.applications.1@gmail.com' });
        await expect(open).toBeVisible();
        const [openBox, gmailItemBox] = await Promise.all([open.boundingBox(), item.boundingBox()]);
        if (!openBox || !gmailItemBox) throw new Error('the open button or its item is not laid out');
        expect(openBox.x + openBox.width).toBeLessThanOrEqual(gmailItemBox.x + gmailItemBox.width + 1);
        await expect(panel.getByRole('alert')).toHaveCount(0);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await sendWith.scrollIntoViewIfNeeded();
        await snapshot(page, 'interviews-followups-gmail', scheme);
        await expectAllHandled(page);
      });
    });
  }
}

test.describe('Interviews at 1280×720', () => {
  test.use({ viewport: VIEWPORTS[0] });

  test('R116: the paragraph and Send with start at the same height', async ({ page }) => {
    await openInterviews(page);
    await page.getByRole('tab', { name: 'Follow-ups (2)' }).click();
    const panel = page.getByRole('tabpanel', { name: 'Follow-ups (2)' });
    // Gmail's extra field makes Send with its tallest.
    await panel.getByRole('combobox', { name: /^Send with/ }).selectOption('gmail');
    await expect(panel.getByRole('textbox', { name: 'Gmail address' })).toBeVisible();
    const paragraph = await panel.getByText(/^LeGaJ opens a draft in your mail client/).boundingBox();
    const sendWith = await panel.getByText('Send with', { exact: true }).boundingBox();
    expect(paragraph && sendWith && Math.abs(paragraph.y - sendWith.y)).toBeLessThanOrEqual(1);
    await expectAllHandled(page);
  });

  test("R116: a 120-character company doesn't widen the round editor", async ({ page }) => {
    const data = baseData(5);
    const [first] = data.applications;
    if (!first) throw new Error('fixture has no applications');
    first.company = 'International Cooperative of Long Names '.repeat(3).trim().padEnd(120, 's');
    await installFakeBackend(page, data);
    await page.goto('/');
    await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: /^Interviews/ }).click();
    await page.getByRole('button', { name: 'Add round' }).click();
    const form = page.getByRole('form', { name: 'Interview round' });
    const picker = form.getByRole('combobox', { name: 'Application' });
    await picker.selectOption({ index: 1 });
    const [formBox, pickerBox] = await Promise.all([form.boundingBox(), picker.boundingBox()]);
    if (!formBox || !pickerBox) throw new Error('the round editor is not laid out');
    expect(pickerBox.x + pickerBox.width).toBeLessThanOrEqual(formBox.x + formBox.width - 8);
    expect(await form.evaluate((f) => f.scrollWidth - f.clientWidth)).toBe(0);
    expect(await horizontalOverflow(page)).toEqual([]);
    await expectAllHandled(page);
  });

  test('R116: choosing a sub-tab moves no other sub-tab', async ({ page }) => {
    await openInterviews(page);
    const tabs = page.getByRole('tablist', { name: 'Interviews sections' }).getByRole('tab');
    const places = (): Promise<number[][]> =>
      tabs.evaluateAll((all) => all.map((t) => [t.getBoundingClientRect().x, t.getBoundingClientRect().width]));
    const before = await places();
    expect(before).toHaveLength(3);
    for (const tab of await tabs.all()) {
      await tab.click();
      await expect(tab).toHaveAttribute('aria-selected', 'true');
      expect(await tab.evaluate((t) => getComputedStyle(t).fontWeight)).toBe('600');
      expect(await places()).toEqual(before);
    }
    await expectAllHandled(page);
  });
});
