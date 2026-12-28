import { expect, test, type Page } from './test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import type { Profile } from '../src/lib/api';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

const JOBS: Profile['experiences'] = [
  {
    id: 'e1',
    company: 'Northwind Logistics',
    title: 'Senior Data Analyst',
    location: 'Manchester',
    start: { year: 2024, month: 1 },
    end: { year: 0, month: 0 },
    current: true,
    bullets: ['Built the weekly demand forecast for 400 stores.', 'Cut stock-outs by 12 %.'],
    tags: ['Analytics'],
  },
  {
    id: 'e2',
    company: 'Fabrikam',
    title: 'Data Analyst',
    location: 'Leeds',
    start: { year: 2021, month: 6 },
    end: { year: 2023, month: 12 },
    current: false,
    bullets: [],
    tags: [],
  },
];

/** Profile with every R59/R60 field and a Research entry (R93) filled, as the resume reader leaves it. */
async function openProfile(page: Page): Promise<void> {
  const data = baseData(5);
  await installFakeBackend(page, {
    ...data,
    profile: {
      ...data.profile,
      linkedIn: 'https://www.linkedin.com/in/alex-rivera-analyst',
      gitHub: 'https://github.com/alexrivera',
      website: 'https://alexrivera.example',
      links: [{ label: 'Writing', url: 'https://blog.alexrivera.example/posts' }],
      experiences: JOBS,
      education: [
        {
          id: 'd1',
          school: 'University of Manchester',
          degree: 'BSc',
          field: 'Economics and Data Science',
          location: 'Manchester',
          start: { year: 2015, month: 9 },
          end: { year: 2018, month: 6 },
          gpa: 'First Class Honours',
          details: 'Dissertation on supply chain forecasting.',
        },
      ],
      projects: [
        {
          id: 'p1',
          name: 'Supply chain forecasting dashboard',
          description: 'A weekly demand forecast for 400 stores, used by the planning team.',
          technologies: ['Python', 'SQL', 'Power BI', 'Prophet'],
          link: 'https://github.com/alexrivera/forecasting-dashboard',
          details: ['Cut stock-outs by 12 %.', 'Replaced a spreadsheet kept by hand.'],
          tags: ['Analytics'],
        },
      ],
      research: [
        {
          id: 'r1',
          name: 'Undergraduate dissertation: forecasting retail demand from weather data',
          description: 'Two years of store sales against daily weather, modelled store by store.',
          technologies: ['R', 'Stata'],
          link: '',
          details: ['Rain cut footfall by 9 % on average.'],
          tags: [],
        },
      ],
      sections: [
        { id: 's1', title: 'Certifications', items: ['Microsoft Certified: Power BI Data Analyst Associate', 'Tableau Desktop Specialist'] },
        { id: 's2', title: 'Languages', items: ['English (native)', 'Spanish (fluent)'] },
      ],
    },
  });
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Profile' }).click();
  await expect(page.getByRole('heading', { level: 2, name: 'About you' })).toBeVisible();
}

/** Opens one of Profile's tabs (R113). */
const openTab = (page: Page, name: string): Promise<void> => page.getByRole('tab', { name, exact: true }).click();

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Profile at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R59/R60/R93: links, projects, research, GPA and extra sections fit, every field styled', async ({ page }) => {
        await openProfile(page);
        await expect(page.getByRole('textbox', { name: 'LinkedIn' })).toHaveValue('https://www.linkedin.com/in/alex-rivera-analyst');
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-resume', scheme);
        await openTab(page, 'Experiences');
        await expect(page.getByRole('heading', { level: 2, name: 'Research' })).toBeVisible();
        await expect(page.getByRole('heading', { level: 2, name: 'Extra sections' })).toBeVisible();
        expect(await page.getByRole('textbox').count()).toBe(0);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        await snapshot(page, 'profile-rows', scheme);

        // Every title open, then every form.
        const titles = page.locator('h3 button[aria-expanded="false"]');
        while ((await titles.count()) > 0) await titles.first().click();
        await expect(page.getByText('Rain cut footfall by 9 % on average.')).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        await snapshot(page, 'profile-rows-open', scheme);
        const edits = page.getByRole('button', { name: /^Edit / });
        while ((await edits.count()) > 0) await edits.first().click();
        await expect(page.getByRole('group', { name: 'Research 1' }).getByRole('textbox', { name: 'Name' })).toHaveValue(
          'Undergraduate dissertation: forecasting retail demand from weather data',
        );
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-experiences', scheme);
        await expectAllHandled(page);
      });

      test('R104: the resume card’s export fits, and says where it saved', async ({ page }) => {
        await openProfile(page);
        const card = page.getByRole('region', { name: 'Resume' });
        await expect(card.getByRole('checkbox', { name: 'Use as my current resume' })).not.toBeChecked();
        await card.getByRole('button', { name: 'Export resume (PDF)' }).click();
        await expect(card.getByRole('status')).toContainText('Saved to C:\\Users\\you\\Documents\\LeGaJ\\Resumes\\Alex Rivera - Resume.pdf.');
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-resume-export', scheme);
        await expectAllHandled(page);
      });

      test('R121: Arrange sections fits, with a group open', async ({ page }) => {
        await openProfile(page);
        const card = page.getByRole('region', { name: 'Resume' });
        await card.getByRole('button', { name: 'Arrange sections' }).click();
        await expect(card.getByRole('textbox', { name: 'Heading for Education' })).toHaveValue('Education and Research');
        await expect(card.getByRole('combobox', { name: 'Published Research' })).toHaveValue('education');
        await expect(card.getByRole('combobox', { name: 'Education' })).toBeDisabled();
        await card.getByRole('combobox', { name: 'Skills' }).scrollIntoViewIfNeeded();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-resume-arrange', scheme);
        await expectAllHandled(page);
      });

      test('R98: the template mode, the note and the guide fit', async ({ page }) => {
        await openProfile(page);
        await openTab(page, 'Letter');
        const mode = page.getByRole('group', { name: 'Template mode' });
        await mode.scrollIntoViewIfNeeded();
        await expect(page.getByRole('radio', { name: /^Strict/ })).toBeChecked();
        await expect(page.getByRole('textbox', { name: /^Note/ })).toHaveValue('Shorter. Plainer words');
        await expect(page.getByRole('group', { name: 'Note suggestions' }).getByRole('button')).toHaveCount(4);
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-template-mode', scheme);
        await page.getByRole('button', { name: 'Edit the current template' }).click();
        const guide = page.getByRole('note', { name: 'Template guide' });
        await guide.scrollIntoViewIfNeeded();
        await expect(guide).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-template-guide', scheme);
        await expectAllHandled(page);
      });
    });
  }
}

test('R113: a bad email on Resume, saved from Experiences, opens Resume with the browser’s own message', async ({ page }) => {
  await openProfile(page);
  const email = page.getByRole('textbox', { name: 'Email' });
  await email.fill('alex.rivera');
  await openTab(page, 'Experiences');
  await expect(email).toBeHidden();
  await page.getByRole('button', { name: 'Save profile' }).click();
  await expect(page.getByRole('tab', { name: 'Resume' })).toHaveAttribute('aria-selected', 'true');
  // The browser shows its message at the field it focuses.
  await expect(email).toBeFocused();
  expect(await email.evaluate((e: HTMLInputElement) => e.validationMessage)).toContain('@');
  await expect(page.getByText('Saved.')).toHaveCount(0);
});

test('R113: the Save bar sits on the window’s bottom edge, with nothing showing under it', async ({ page }) => {
  await openProfile(page);
  const bar = page.locator('.bar');
  const gap = (): Promise<number> => bar.evaluate((b) => Math.abs(window.innerHeight - b.getBoundingClientRect().bottom));
  expect(await gap()).toBeLessThanOrEqual(1);
  await openTab(page, 'Experiences');
  expect(await gap()).toBeLessThanOrEqual(1);
});

test.describe('R113 at 1280 px', () => {
  test.use({ viewport: { width: 1280, height: 720 } });

  test('R113: a 200-character title wraps, and its Edit button keeps its place', async ({ page }) => {
    const long = `Senior ${'Forecasting'.repeat(17)} Analyst`.slice(0, 200);
    const data = baseData(5);
    const [first] = JOBS;
    if (!first) throw new Error('no sample job');
    await installFakeBackend(page, { ...data, profile: { ...data.profile, experiences: [{ ...first, title: long }, { ...first, id: 'short' }] } });
    await page.goto('/');
    await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Profile' }).click();
    await openTab(page, 'Experiences');
    const edits = page.getByRole('button', { name: /^Edit / });
    const [a, b] = [await edits.nth(0).boundingBox(), await edits.nth(1).boundingBox()];
    expect(a?.x).toBe(b?.x);
    expect(a?.width).toBe(b?.width);
    expect(await horizontalOverflow(page)).toEqual([]);
  });
});
