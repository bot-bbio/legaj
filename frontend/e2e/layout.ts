/**
 * Layout checks for the real-browser suite (R70, C56). Each returns a list of
 * human-readable problems, empty when the layout is right, so a failure says
 * what is wrong and where. jsdom has no layout engine; these run in Edge,
 * the engine WebView2 uses.
 */
import type { Page } from '@playwright/test';

export const VIEWPORTS = [
  { width: 1280, height: 720 },
  { width: 1366, height: 768 },
  { width: 1920, height: 1080 },
] as const;

export const SCHEMES = ['light', 'dark'] as const;

/**
 * Elements whose content is wider than their box, so they scroll or clip
 * sideways (G7). Text cut on purpose with an ellipsis, and form fields
 * holding long values, are not overflow, nor is a link whose long text ends
 * in an ellipsis. An ellipsis box that hides a whole control (it starts past
 * the box's right edge) is overflow: that control can't be reached
 * (gate V3-1 F2, r2).
 */
export async function horizontalOverflow(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const describe = (el: Element): string => {
      const role = el.getAttribute('role');
      const label = el.getAttribute('aria-label');
      const cls = typeof el.className === 'string' && el.className.trim() ? '.' + el.className.trim().split(/\s+/).join('.') : '';
      return el.tagName.toLowerCase() + cls + (role ? `[role=${role}]` : '') + (label ? `[aria-label="${label}"]` : '');
    };
    const out: string[] = [];
    const doc = document.scrollingElement;
    if (doc && doc.scrollWidth > doc.clientWidth + 1) out.push(`the page (${doc.scrollWidth}px > ${doc.clientWidth}px)`);
    for (const el of Array.from(document.querySelectorAll('body *'))) {
      if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement) continue;
      const s = getComputedStyle(el);
      if (s.display === 'none' || s.overflowX === 'visible') continue;
      if (s.textOverflow === 'ellipsis') {
        const right = el.getBoundingClientRect().right;
        const controls = el.querySelectorAll('button, a[href], input, select, textarea, [role=button], [tabindex]:not([tabindex="-1"])');
        const hidesControls = Array.from(controls).some((c) => c.getBoundingClientRect().left >= right - 1);
        if (!hidesControls) continue;
      }
      if (el.scrollWidth > el.clientWidth + 1) out.push(`${describe(el)} (${el.scrollWidth}px > ${el.clientWidth}px)`);
    }
    return out;
  });
}

/**
 * Controls that stick out of their table cell, over the next column or past
 * the row's end (R46, R48). A cell's overflow is visible, so the overflow
 * check above can't see this: each button, select and checkbox must sit
 * inside its cell's box. Only the first ten problems are listed.
 */
export async function cellOverflow(page: Page, tableLabel: string): Promise<string[]> {
  return page.evaluate((label) => {
    const table = document.querySelector(`[role=table][aria-label="${label}"]`);
    if (!table) return [`no table labelled "${label}"`];
    const out: string[] = [];
    for (const cell of Array.from(table.querySelectorAll('[role=cell], [role=columnheader]'))) {
      const c = cell.getBoundingClientRect();
      if (c.width === 0) continue;
      for (const el of Array.from(cell.querySelectorAll('button, select, input'))) {
        const r = el.getBoundingClientRect();
        if (r.width === 0) continue;
        if (r.left >= c.left - 1 && r.right <= c.right + 1) continue;
        const name = el.getAttribute('aria-label') ?? el.textContent?.trim() ?? el.tagName;
        out.push(
          `"${name}" (${Math.round(r.left)}–${Math.round(r.right)}px) sticks out of its cell (${Math.round(c.left)}–${Math.round(c.right)}px)`,
        );
      }
    }
    return out.slice(0, 10);
  }, tableLabel);
}

/**
 * Columns whose header doesn't sit over its cells. Every part of the table a
 * user can scroll sideways is first scrolled fully right, as a user would;
 * V2's body scrolled while its header row stayed put (C52).
 */
export async function headerMisalignment(page: Page, tableLabel: string): Promise<string[]> {
  return page.evaluate((label) => {
    const table = document.querySelector(`[role=table][aria-label="${label}"]`);
    if (!table) return [`no table labelled "${label}"`];
    for (const el of [table, ...Array.from(table.querySelectorAll('*'))]) {
      const x = getComputedStyle(el).overflowX;
      if ((x === 'auto' || x === 'scroll') && el.scrollWidth > el.clientWidth) el.scrollLeft = el.scrollWidth;
    }
    const headers = Array.from(table.querySelectorAll('[role=columnheader]'));
    const row = Array.from(table.querySelectorAll('[role=row]')).find((r) => r.querySelector('[role=cell]'));
    const cells = row ? Array.from(row.querySelectorAll(':scope > [role=cell]')) : [];
    if (headers.length === 0 || headers.length !== cells.length) {
      return [`${headers.length} header cells but ${cells.length} cells in the first row`];
    }
    const out: string[] = [];
    headers.forEach((h, i) => {
      const a = h.getBoundingClientRect();
      const b = cells[i]?.getBoundingClientRect();
      if (!b) return;
      if (Math.abs(a.left - b.left) > 1 || Math.abs(a.right - b.right) > 1) {
        const name = h.textContent?.trim() || `column ${i + 1}`;
        out.push(`"${name}": header ${Math.round(a.left)}–${Math.round(a.right)}px, cells ${Math.round(b.left)}–${Math.round(b.right)}px`);
      }
    });
    return out;
  }, tableLabel);
}

/**
 * Side panels (R50): a panel beside the view or laid over it, instead of
 * across the page.
 * - A panel (complementary, aside) is a side column when some element
 *   outside it, at any level up the tree, shares its rows but not its
 *   columns, so one inside wrappers is found and a full-width one in a
 *   centred column isn't (gate V3-1 CR5, F2).
 * - A section or region is held to the same test only when it's narrow
 *   (under 40% of the area): equal cards side by side are a grid, not a
 *   panel (gate V3-1 r2).
 * - Any of them positioned fixed or absolute and narrower than the view is
 *   a panel laid over it, like a drawer (R50: "not an overlay on another
 *   view"; gate V3-1 r2 C2-1). Overlays that aren't regions (a toast, a
 *   dialog) aren't columns, so they never count as content beside a region.
 * For a region inside `main` the search stops at `main`: the app's own
 * navigation beside it is R44's concern. The Files tab's details pane is
 * the one allowed split, marked `data-allowed-split`; an archtest keeps that
 * attribute in Files.svelte.
 */
export async function sideColumns(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const visible = (r: DOMRect): boolean => r.width > 0 && r.height > 0;
    const overlay = (el: Element): boolean => ['fixed', 'absolute'].includes(getComputedStyle(el).position);
    const viewWidth = document.documentElement.clientWidth;
    const regions = document.querySelectorAll('[role=complementary], [role=region], aside, section');
    return Array.from(regions).flatMap((el) => {
      if (el.closest('[data-allowed-split]')) return [];
      const r = el.getBoundingClientRect();
      if (!visible(r)) return [];
      const name = el.getAttribute('aria-label') ?? el.tagName.toLowerCase();
      if (overlay(el)) {
        return r.width < viewWidth * 0.9 ? [`"${name}" is a ${Math.round(r.width)}px panel laid over the view`] : [];
      }
      const panel = el.matches('[role=complementary], aside');
      const stop = el.closest('main')?.parentElement ?? document.documentElement;
      for (let branch: Element = el, area = el.parentElement; area && area !== stop; branch = area, area = area.parentElement) {
        const width = area.getBoundingClientRect().width;
        if (!panel && r.width >= width * 0.4) continue;
        const beside = Array.from(area.children).some((sib) => {
          if (sib === branch || overlay(sib)) return false;
          const s = sib.getBoundingClientRect();
          const sameRows = s.top < r.bottom - 1 && s.bottom > r.top + 1;
          const otherColumns = s.right <= r.left + 1 || s.left >= r.right - 1;
          return visible(s) && sameRows && otherColumns;
        });
        if (beside) {
          return [`"${name}" is a ${Math.round(r.width)}px column beside other content in a ${Math.round(width)}px area`];
        }
      }
      return [];
    });
  });
}

/**
 * Text fields that missed the app's field style and show the browser's bare
 * default: its own font and square corners. The style picks fields by type,
 * so an input with no type, or a type the list doesn't name, slips through
 * (item 28's Details did).
 */
export async function unstyledFields(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const font = getComputedStyle(document.body).fontFamily;
    const notText = new Set(['checkbox', 'radio', 'hidden', 'file', 'range', 'color', 'button', 'submit', 'reset', 'image']);
    const out: string[] = [];
    for (const el of Array.from(document.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>('input, select, textarea'))) {
      if (el instanceof HTMLInputElement && notText.has(el.type)) continue;
      if (el.getBoundingClientRect().width === 0) continue;
      const s = getComputedStyle(el);
      if (s.fontFamily === font && parseFloat(s.borderTopLeftRadius) > 0) continue;
      const name = el.getAttribute('aria-label') ?? el.labels?.[0]?.textContent?.trim() ?? el.tagName.toLowerCase();
      const type = el instanceof HTMLInputElement ? ` (type ${el.getAttribute('type') ?? 'none'})` : '';
      out.push(`"${name}"${type} has the browser's bare style`);
    }
    return out.slice(0, 10);
  });
}

/** Saves a screenshot for the gate's visual review (R70). */
export async function snapshot(page: Page, name: string, scheme: string): Promise<void> {
  const { width, height } = page.viewportSize() ?? { width: 0, height: 0 };
  await page.screenshot({ path: `e2e/out/screens/${name}-${width}x${height}-${scheme}.png`, fullPage: false });
}
