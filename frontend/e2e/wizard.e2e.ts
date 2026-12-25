import { expect, test } from '@playwright/test';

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
    });
  }
}
