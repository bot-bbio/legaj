/**
 * The brand theme's rules, checked on the stylesheets themselves (R76, D53).
 *
 * style.css holds every colour as a token with a light and a dark value.
 * These tests read each token in both modes and prove that text tokens on
 * background tokens pass WCAG AA (4.5:1), and so does every rule that sets
 * both a text colour and a background. They also prove that colours appear
 * only as tokens, that Sun Amber and the stage fills are never text, and
 * that motion is colour or opacity only, at most 150 ms.
 */
import { describe, expect, it } from 'vitest';

import ofl from './assets/fonts/OFL.txt?raw';
import { STAGES } from './lib/stages';
import globalCss from './style.css?raw';

type Mode = 'light' | 'dark';
const MODES: readonly Mode[] = ['light', 'dark'];

const components = import.meta.glob('./**/*.svelte', { query: '?raw', import: 'default', eager: true }) as Record<
  string,
  string
>;

const stripComments = (css: string): string => css.replace(/\/\*[\s\S]*?\*\//g, '');

/** The :root block's colour tokens, each with its light and dark value. */
function readTokens(css: string): Map<string, Record<Mode, string>> {
  const root = /:root\s*\{([^}]*)\}/.exec(stripComments(css))?.[1] ?? '';
  const out = new Map<string, Record<Mode, string>>();
  for (const m of root.matchAll(/--([a-z0-9-]+)\s*:\s*([^;]+);/g)) {
    const name = m[1] ?? '';
    const value = (m[2] ?? '').trim();
    const pair = /^light-dark\(\s*(#[0-9a-f]{6})\s*,\s*(#[0-9a-f]{6})\s*\)$/i.exec(value);
    if (pair) out.set(name, { light: pair[1] ?? '', dark: pair[2] ?? '' });
    else if (/^#[0-9a-f]{6}$/i.test(value)) out.set(name, { light: value, dark: value });
  }
  return out;
}
const tokens = readTokens(globalCss);

function token(name: string, mode: Mode): string {
  const t = tokens.get(name);
  if (!t) throw new Error(`style.css defines no colour token --${name}`);
  return t[mode];
}

/** WCAG 2's relative luminance of a #rrggbb colour. */
function luminance(hex: string): number {
  const channel = (i: number): number => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}

function contrast(a: string, b: string): number {
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

interface Rule {
  file: string;
  selector: string;
  decls: Map<string, string>;
}

/** Every rule in style.css and in each component's <style>. */
function readRules(): Rule[] {
  const sheets: [string, string][] = [['style.css', globalCss]];
  for (const [file, source] of Object.entries(components)) {
    const css = [...source.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1] ?? '').join('\n');
    sheets.push([file, css]);
  }
  const out: Rule[] = [];
  for (const [file, css] of sheets) {
    for (const m of stripComments(css).matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      const decls = new Map<string, string>();
      for (const d of (m[2] ?? '').split(';')) {
        const i = d.indexOf(':');
        if (i > 0) decls.set(d.slice(0, i).trim().toLowerCase(), d.slice(i + 1).trim());
      }
      out.push({ file, selector: (m[1] ?? '').trim().replace(/\s+/g, ' '), decls });
    }
  }
  return out;
}
const rules = readRules();
const where = (r: Rule): string => `${r.file} ${r.selector}`;
const tokenOf = (value: string | undefined): string | undefined => /^var\(--([a-z0-9-]+)\)$/.exec(value ?? '')?.[1];

// Text on the page's backgrounds; the strong fills carry their own text colour.
const TEXT = ['text', 'muted', 'accent', 'danger'];
const BACKGROUNDS = ['bg', 'surface', 'hover', 'accent-soft'];
const FILLS: Record<string, string> = { accent: 'on-accent', danger: 'on-danger', text: 'bg' };
// Colours that are only ever fills: Sun Amber is never text (R76).
const FILL_ONLY = /^(stage-|sun$|tile$|on-tile$|border$|bar$)/;

describe('R76 contrast', () => {
  it("the contrast maths matches WCAG's", () => {
    expect(contrast('#000000', '#ffffff')).toBeCloseTo(21, 5);
    expect(contrast('#767676', '#ffffff')).toBeGreaterThanOrEqual(4.5);
    expect(contrast('#777777', '#ffffff')).toBeLessThan(4.5);
  });

  for (const mode of MODES) {
    it(`every text token passes AA on every background, ${mode}`, () => {
      const failing: string[] = [];
      for (const text of TEXT) {
        for (const bg of BACKGROUNDS) {
          const ratio = contrast(token(text, mode), token(bg, mode));
          if (ratio < 4.5) failing.push(`--${text} on --${bg}: ${ratio.toFixed(2)}`);
        }
      }
      for (const [fill, on] of Object.entries(FILLS)) {
        const ratio = contrast(token(on, mode), token(fill, mode));
        if (ratio < 4.5) failing.push(`--${on} on --${fill}: ${ratio.toFixed(2)}`);
      }
      expect(failing).toEqual([]);
    });

    it(`every rule's own text and background pass AA, ${mode}`, () => {
      const failing: string[] = [];
      for (const r of rules) {
        const fg = tokenOf(r.decls.get('color'));
        const bg = tokenOf(r.decls.get('background') ?? r.decls.get('background-color'));
        if (!fg || !bg) continue;
        const ratio = contrast(token(fg, mode), token(bg, mode));
        if (ratio < 4.5) failing.push(`${where(r)}: --${fg} on --${bg}, ${ratio.toFixed(2)}`);
      }
      expect(failing).toEqual([]);
    });
  }

  it("R109: the bar's text passes AA", () => {
    for (const mode of MODES) {
      for (const text of ['bar-tab', 'bar-current', 'wordmark']) {
        expect(contrast(token(text, mode), token('bar', mode)), `--${text}, ${mode}`).toBeGreaterThanOrEqual(4.5);
      }
      expect(contrast(token('on-sun', mode), token('sun', mode)), `the due count, ${mode}`).toBeGreaterThanOrEqual(4.5);
    }
  });

  it('R109: amber is text only for the J, at 3:1 and a large bold size', () => {
    const amber = rules.filter((r) => {
      const name = tokenOf(r.decls.get('color'));
      return name !== undefined && MODES.some((m) => tokens.get(name)?.[m].toLowerCase() === '#ffb43a');
    });
    expect(amber.map(where)).toEqual(['./components/Wordmark.svelte .j']);
    for (const mode of MODES) expect(contrast(token('wordmark-j', mode), token('bar', mode))).toBeGreaterThanOrEqual(3);
    // WCAG's large bold text: 14 pt, 18.66 px. The page's rem is 15 px.
    const size = rules.find((r) => where(r) === './components/Wordmark.svelte .wordmark')?.decls.get('font-size') ?? '';
    expect(size).toMatch(/rem$/);
    expect(parseFloat(size) * 15).toBeGreaterThanOrEqual(18.66);
    expect(rules.find((r) => r.file === 'style.css' && r.selector === ':root')?.decls.get('font-size')).toBe('15px');
  });

  it('a strong fill always sets its own text colour', () => {
    const missing = rules
      .filter((r) => {
        const bg = tokenOf(r.decls.get('background') ?? r.decls.get('background-color'));
        return bg !== undefined && bg in FILLS && !r.decls.has('color');
      })
      .map(where);
    expect(missing).toEqual([]);
  });
});

describe('R76 tokens', () => {
  it('colours appear only as tokens, never as literals', () => {
    const literal = /#[0-9a-f]{3,8}\b|\b(rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(|\b(white|black)\b/i;
    const found: string[] = [];
    for (const r of rules) {
      if (r.selector === ':root') continue;
      for (const [prop, value] of r.decls) {
        if (prop.startsWith('--') || prop === 'box-shadow' || prop === 'text-shadow') continue;
        if (literal.test(value)) found.push(`${where(r)} ${prop}: ${value}`);
      }
    }
    expect(found).toEqual([]);
  });

  it('text colours are text tokens: Sun Amber, the stage fills and the tile are never text', () => {
    const allowed = /^(var\(--[a-z0-9-]+\)|inherit|currentcolor|transparent)$/i;
    const bad: string[] = [];
    for (const r of rules) {
      const value = r.decls.get('color');
      if (value === undefined) continue;
      const name = tokenOf(value);
      if (!allowed.test(value) || (name !== undefined && (!tokens.has(name) || FILL_ONLY.test(name)))) {
        bad.push(`${where(r)} color: ${value}`);
      }
    }
    expect(bad).toEqual([]);
  });

  it('every colour a style names is a token style.css defines', () => {
    const unknown: string[] = [];
    for (const r of rules) {
      for (const [prop, value] of r.decls) {
        if (prop.startsWith('--')) continue;
        for (const m of value.matchAll(/var\(--([a-z0-9-]+)\)/g)) {
          const name = m[1] ?? '';
          if (/color|background|border|outline|fill|stroke|shadow/.test(prop) && !tokens.has(name)) {
            unknown.push(`${where(r)} ${prop}: --${name}`);
          }
        }
      }
    }
    expect(unknown).toEqual([]);
  });

  it('every stage has a fill: Blue at 40, 60, 80 and 100 % (Sky when dark, its first two lifted off the card), then Sun Amber for Offer', () => {
    const mix = (fg: string, bg: string, share: number): number[] =>
      [1, 3, 5].map((i) => Math.round(share * parseInt(fg.slice(i, i + 2), 16) + (1 - share) * parseInt(bg.slice(i, i + 2), 16)));
    const channels = (hex: string): number[] => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    const ramp: [string, number][] = [
      ['lead', 0.4],
      ['ready', 0.6],
      ['applied', 0.8],
      ['interviewing', 1],
    ];
    for (const s of STAGES) expect(tokens.has(`stage-${s.id}`), `--stage-${s.id}`).toBe(true);
    for (const [stage, share] of ramp) {
      const light = channels(token(`stage-${stage}`, 'light'));
      const dark = channels(token(`stage-${stage}`, 'dark'));
      mix('#1f5fbf', '#ffffff', share).forEach((c, i) => expect(Math.abs((light[i] ?? -9) - c), `${stage} light`).toBeLessThanOrEqual(1));
      // Night's cards are lighter than its page, so Lead and Ready are picked by hand (R108).
      if (stage === 'lead' || stage === 'ready') continue;
      mix('#7fb0ff', '#15191f', share).forEach((c, i) => expect(Math.abs((dark[i] ?? -9) - c), `${stage} dark`).toBeLessThanOrEqual(1));
    }
    expect(token('stage-offer', 'light').toLowerCase()).toBe('#ffb43a');
    expect(token('stage-offer', 'dark').toLowerCase()).toBe('#ffb43a');
  });

  it('R108: Daylight and Night hold the values the user picked', () => {
    const picked: Record<string, [string, string]> = {
      bg: ['#e4edfb', '#15191f'], // Mist, Night
      surface: ['#ffffff', '#252c36'],
      hover: ['#dbe6f8', '#323c4a'],
      'accent-soft': ['#cfe0fa', '#263d63'],
      border: ['#9db7de', '#4b586b'],
      text: ['#1c2430', '#f1f4f9'],
      muted: ['#4a5668', '#b3bdca'],
      accent: ['#1f5fbf', '#7fb0ff'],
      danger: ['#a51d13', '#ff8a7a'],
    };
    for (const [name, [light, dark]] of Object.entries(picked)) {
      expect(token(name, 'light').toLowerCase(), `--${name} in Daylight`).toBe(light);
      expect(token(name, 'dark').toLowerCase(), `--${name} in Night`).toBe(dark);
    }
    expect(token('stage-lead', 'dark').toLowerCase()).toBe('#54709f');
    expect(token('stage-ready', 'dark').toLowerCase()).toBe('#6385bb');
  });

  it("the brand's colours are the brand docs' (R76, D58)", () => {
    expect(token('text', 'light').toLowerCase()).toBe('#1c2430'); // Ink
    expect(token('accent', 'light').toLowerCase()).toBe('#1f5fbf'); // LeGaJ Blue
    expect(token('accent', 'dark').toLowerCase()).toBe('#7fb0ff'); // Sky
    expect(token('bg', 'light').toLowerCase()).toBe('#e4edfb'); // Mist (R108)
    expect(token('bg', 'dark').toLowerCase()).toBe('#15191f'); // Night
    expect(token('sun', 'light').toLowerCase()).toBe('#ffb43a'); // Sun Amber
    // The bar is the same in Daylight and Night (R109).
    for (const mode of MODES) {
      expect(token('bar', mode).toLowerCase()).toBe('#1f5fbf');
      expect(token('wordmark', mode).toLowerCase()).toBe('#ffffff');
      expect(token('wordmark-j', mode).toLowerCase()).toBe('#ffb43a');
      expect(token('tile', mode).toLowerCase()).toBe('#ffffff');
      expect(token('on-tile', mode).toLowerCase()).toBe('#1f5fbf');
    }
  });
});

describe('R76 motion (D53)', () => {
  const ALLOWED = new Set([
    'color',
    'background-color',
    'border-color',
    'outline-color',
    'text-decoration-color',
    'opacity',
    'fill',
    'stroke',
  ]);
  const ms = (value: string): number[] =>
    [...value.matchAll(/(\d*\.?\d+)(ms|s)\b/g)].map((m) => Number(m[1]) * (m[2] === 's' ? 1000 : 1));

  it('transitions are colour or opacity only, at most 150 ms; nothing animates', () => {
    const bad: string[] = [];
    for (const r of rules) {
      for (const [prop, value] of r.decls) {
        if (prop.startsWith('animation') || r.selector.includes('@keyframes')) bad.push(`${where(r)} ${prop}`);
        if (prop === 'transition' || prop === 'transition-property' || prop === 'transition-duration') {
          for (const part of value.split(',')) {
            const words = part.trim().split(/\s+/);
            const property = words.find((w) => !/^\d|^(ease|linear|step|cubic)/.test(w));
            if (prop !== 'transition-duration' && (property === undefined || !ALLOWED.has(property))) {
              bad.push(`${where(r)} ${prop}: ${part.trim()}`);
            }
            if (ms(part).some((d, i) => i === 0 && d > 150)) bad.push(`${where(r)} ${prop}: ${part.trim()} is over 150 ms`);
          }
        }
      }
    }
    const sources: [string, string][] = [['style.css', globalCss], ...Object.entries(components)];
    for (const [file, source] of sources) {
      if (/@keyframes/.test(source)) bad.push(`${file} has @keyframes`);
    }
    expect(bad).toEqual([]);
  });
});

describe('R76 type', () => {
  const declsFor = (selector: string): Map<string, string> | undefined =>
    rules.find((r) => r.file === 'style.css' && r.selector === selector)?.decls;

  it('Manrope ExtraBold is bundled with its licence, for the wordmark and headings; text is Segoe UI', () => {
    const face = rules.find((r) => r.selector === '@font-face' && /manrope/i.test(r.decls.get('font-family') ?? ''));
    expect(face?.decls.get('src')).toMatch(/url\(['"]?\.\/assets\/fonts\/Manrope-wght\.ttf['"]?\)/);
    expect(face?.decls.get('font-weight')).toBe('200 800');
    expect(ofl).toContain('The Manrope Project Authors');
    expect(ofl).toContain('SIL Open Font License, Version 1.1');

    const headings = declsFor('h1, h2, h3, .wordmark');
    expect(headings?.get('font-family')).toMatch(/^'Manrope'/);
    expect(headings?.get('font-weight')).toBe('800');
    expect(declsFor(':root')?.get('font-family')).toMatch(/^'Segoe UI'/);
  });
});
