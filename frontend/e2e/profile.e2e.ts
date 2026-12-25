import { expect, test, type Page } from '@playwright/test';

import { expectAllHandled, installFakeBackend } from './fake-backend';
import { baseData } from './fixtures';
import { SCHEMES, VIEWPORTS, horizontalOverflow, sideColumns, snapshot, unstyledFields } from './layout';

/** Profile with every R59/R60 field filled, as the resume reader leaves it. */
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
      sections: [
        { id: 's1', title: 'Certifications', items: ['Microsoft Certified: Power BI Data Analyst Associate', 'Tableau Desktop Specialist'] },
        { id: 's2', title: 'Languages', items: ['English (native)', 'Spanish (fluent)'] },
      ],
    },
  });
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Profile' }).click();
  await expect(page.getByRole('heading', { level: 2, name: 'Projects' })).toBeVisible();
}

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test.describe(`Profile at ${viewport.width}×${viewport.height} ${scheme}`, () => {
      test.use({ viewport, colorScheme: scheme });

      test('R59/R60: links, projects, GPA and extra sections fit, every field styled', async ({ page }) => {
        await openProfile(page);
        await expect(page.getByRole('textbox', { name: 'LinkedIn' })).toHaveValue('https://www.linkedin.com/in/alex-rivera-analyst');
        await expect(page.getByRole('heading', { level: 2, name: 'Extra sections' })).toBeVisible();
        expect(await horizontalOverflow(page)).toEqual([]);
        expect(await sideColumns(page)).toEqual([]);
        expect(await unstyledFields(page)).toEqual([]);
        await snapshot(page, 'profile-full', scheme);
        await expectAllHandled(page);
      });
    });
  }
}
