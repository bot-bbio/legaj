import { expect, test } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

const STEPS = ['Welcome', 'Gemini key', 'Save folder', 'Resume', 'Review profile', 'Letter style', 'Clipper'];

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Setup wizard at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R65: every step, with no overflow and no side panel', async ({ page }) => {
        const data = baseData(0);
        data.onboarding = { finished: false, steps: data.onboarding.steps.map((s) => ({ ...s, done: false })) };
        await installFakeBackend(page, data);
        await page.goto('/');
        await expect(page.getByRole('heading', { level: 1, name: 'Set up LeGaJ' })).toBeVisible();
        const progress = page.getByRole('list', { name: 'Setup steps' });
        for (const step of STEPS) {
          await progress.getByRole('button', { name: step }).click();
          await expect(progress.getByRole('button', { name: step })).toHaveAttribute('aria-current', 'step');
          // The fixture's template is the user's own: its mode and note load with the step (R98).
          if (step === 'Letter style') await expect(page.getByRole('group', { name: 'Template mode' })).toBeVisible();
          expect(await horizontalOverflow(page), step).toEqual([]);
          expect(await sideColumns(page), step).toEqual([]);
          expect(await unstyledFields(page), step).toEqual([]);
          await snapshot(page, `wizard-${step.toLowerCase().replace(/ /g, '-')}`, scheme);
        }
        await expectAllHandled(page);
      });

      test('R104: with no resume, the resume step offers to build one from the profile', async ({ page }) => {
        const data = baseData(0);
        data.onboarding = { finished: false, steps: data.onboarding.steps.map((s) => ({ ...s, done: false })) };
        data.resume = { id: 0, fileName: '', sizeBytes: 0, uploadedAt: '' };
        await installFakeBackend(page, data);
        await page.goto('/');
        await page.getByRole('list', { name: 'Setup steps' }).getByRole('button', { name: 'Resume' }).click();
        await expect(page.getByRole('button', { name: 'Build one from your profile' })).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        await snapshot(page, 'wizard-resume-none', scheme);
        await page.getByRole('list', { name: 'Setup steps' }).getByRole('button', { name: 'Review profile' }).click();
        await expect(page.getByRole('button', { name: 'Export as PDF' })).toBeVisible();
        await expect(page.getByRole('checkbox', { name: 'Use as my current resume' })).toHaveCount(0);
        expect(await horizontalOverflow(page)).toEqual([]);
        await snapshot(page, 'wizard-review-none', scheme);
        await expectAllHandled(page);
      });
    });
  }
}
