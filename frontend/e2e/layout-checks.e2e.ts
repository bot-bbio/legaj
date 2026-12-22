/**
 * The layout checks themselves, on tiny pages with a known answer, so a pass
 * elsewhere means "the layout is right", not "the check is blind" (R70).
 * Each test names the requirement its check serves: R46 (nothing scrolls
 * sideways, headers over their columns) or R50 (no side panels).
 */
import { expect, test } from '@playwright/test';

import { cellOverflow, headerMisalignment, horizontalOverflow, sideColumns, unstyledFields } from './layout';

const grid = 'display:grid;grid-template-columns:200px 300px 200px';

test('R46: a table that fits has no overflow and aligned headers', async ({ page }) => {
  await page.setContent(`
    <div role="table" aria-label="T" style="width:800px">
      <div role="row" style="${grid}"><span role="columnheader">A</span><span role="columnheader">B</span><span role="columnheader">C</span></div>
      <div role="row" style="${grid}"><span role="cell">1</span><span role="cell">2</span><span role="cell">3</span></div>
    </div>`);
  expect(await horizontalOverflow(page)).toEqual([]);
  expect(await headerMisalignment(page, 'T')).toEqual([]);
});

test("R46: V2's shape, a body that scrolls sideways under a fixed header row", async ({ page }) => {
  await page.setContent(`
    <div role="table" aria-label="T" style="width:400px;overflow:hidden">
      <div role="row" style="${grid}"><span role="columnheader">A</span><span role="columnheader">B</span><span role="columnheader">C</span></div>
      <div style="overflow-y:auto;height:100px">
        <div role="row" style="${grid}"><span role="cell">1</span><span role="cell">2</span><span role="cell">3</span></div>
      </div>
    </div>`);
  expect(await horizontalOverflow(page)).not.toEqual([]);
  const problems = await headerMisalignment(page, 'T');
  expect(problems.length).toBe(3);
  expect(problems[0]).toContain('"A"');
});

test('R46: text cut on purpose with an ellipsis is not overflow', async ({ page }) => {
  await page.setContent(`
    <div style="width:100px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">a very long company name that does not fit</div>
    <input style="width:60px" value="a very long value that does not fit either">
    <div style="width:120px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap"><a href="#x">A very long job title that ends in an ellipsis</a></div>`);
  expect(await horizontalOverflow(page)).toEqual([]);
});

test('R46: an ellipsis box that hides whole controls is overflow', async ({ page }) => {
  await page.setContent(`
    <div style="width:120px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">
      <button>Generate</button><button>Review</button><button>Open posting</button>
    </div>`);
  expect(await horizontalOverflow(page)).not.toEqual([]);
});

test('R48: a control wider than its cell sticks out of it; one that fits does not', async ({ page }) => {
  await page.setContent(`
    <div role="table" aria-label="T" style="width:800px">
      <div role="row" style="display:grid;grid-template-columns:200px 60px 200px">
        <span role="cell"><button>Fits</button></span>
        <span role="cell"><button style="white-space:nowrap">Generate letter</button></span>
        <span role="cell"><select aria-label="Stage"><option>Interviewing</option></select></span>
      </div>
    </div>`);
  const problems = await cellOverflow(page, 'T');
  expect(problems).toHaveLength(1);
  expect(problems[0]).toContain('"Generate letter"');
});

test('R50: a complementary region beside content is a side column; one across the page is not', async ({ page }) => {
  await page.setContent(`
    <div style="display:grid;grid-template-columns:1fr 300px;width:1000px">
      <div>table</div><div role="complementary" aria-label="Review">panel</div>
    </div>
    <div style="width:1000px"><aside aria-label="Checklist">across the page</aside></div>
    <div data-allowed-split style="display:grid;grid-template-columns:1fr 1fr;width:1000px">
      <div>files</div><div role="complementary" aria-label="Details">pane</div>
    </div>`);
  expect(await sideColumns(page)).toEqual(['"Review" is a 300px column beside other content in a 1000px area']);
});

test('R50: a side column is found inside a wrapper, and as a narrow section', async ({ page }) => {
  await page.setContent(`
    <div style="display:grid;grid-template-columns:1fr 300px;width:1000px">
      <div>table</div>
      <div class="side"><div><aside aria-label="Review">panel</aside></div></div>
    </div>
    <div style="display:flex;width:1000px">
      <div style="flex:1">table</div><section aria-label="Answers" style="width:280px">panel</section>
    </div>`);
  expect(await sideColumns(page)).toEqual([
    '"Review" is a 300px column beside other content in a 1000px area',
    '"Answers" is a 280px column beside other content in a 1000px area',
  ]);
});

test('R50: sections of equal width side by side are a card grid, not a side column', async ({ page }) => {
  await page.setContent(`
    <main style="display:grid;grid-template-columns:1fr 1fr;gap:16px;width:1000px">
      <section aria-label="Links">links</section><section aria-label="Skills">skills</section>
    </main>`);
  expect(await sideColumns(page)).toEqual([]);
});

test('R50: a panel laid over the view (a fixed drawer) is a side panel', async ({ page }) => {
  await page.setContent(`
    <main>
      <div>toolbar</div>
      <div style="height:600px">table</div>
      <aside aria-label="Review" style="position:fixed;top:0;right:0;width:360px;height:100%">panel</aside>
    </main>`);
  await page.setViewportSize({ width: 1280, height: 720 });
  expect(await sideColumns(page)).toEqual(['"Review" is a 360px panel laid over the view']);
});

test('R50: an overlay (a fixed toast) next to a section is not a column beside it', async ({ page }) => {
  await page.setContent(`
    <main style="width:1000px">
      <section aria-label="Resume" style="width:200px">card</section>
      <div role="status" style="position:fixed;top:0;right:0;width:150px">Deleted. Undo</div>
    </main>`);
  expect(await sideColumns(page)).toEqual([]);
});

test("R50: the app's navigation beside main doesn't make its sections side columns; a panel in main still is", async ({ page }) => {
  await page.setContent(`
    <div style="display:grid;grid-template-columns:200px 1fr;width:1200px">
      <nav aria-label="Main">tabs</nav>
      <main>
        <section aria-label="Resume">card</section>
        <div style="display:grid;grid-template-columns:1fr 300px">
          <div>table</div><aside aria-label="Review">panel</aside>
        </div>
      </main>
    </div>`);
  expect(await sideColumns(page)).toEqual(['"Review" is a 300px column beside other content in a 1000px area']);
});

test('R50: a full-width region in a centred column is not a side column', async ({ page }) => {
  await page.setContent(`
    <main style="max-width:700px;margin:0 auto">
      <h1>Profile</h1>
      <section aria-label="Links"><p>links</p></section>
      <aside aria-label="Checklist"><p>across the column</p></aside>
    </main>`);
  await page.setViewportSize({ width: 1400, height: 800 });
  expect(await sideColumns(page)).toEqual([]);
});

test("R50: a field the app's style doesn't reach is bare; a styled one, a checkbox and a hidden field are not", async ({ page }) => {
  await page.setContent(`
    <style>
      body { font-family: Georgia, serif; }
      input[type='text'], select { font: inherit; border-radius: 6px; }
    </style>
    <label><span>Company</span><input value="Acme" /></label>
    <label><span>Role</span><input type="text" value="Analyst" /></label>
    <label><span>Added</span><input type="date" /></label>
    <select aria-label="Stage"><option>Lead</option></select>
    <input type="checkbox" aria-label="Pick" />
    <input type="text" aria-label="Gone" style="display:none" />`);
  expect(await unstyledFields(page)).toEqual([
    '"Company" (type none) has the browser\'s bare style',
    '"Added" (type date) has the browser\'s bare style',
  ]);
});
