import type { YearMonth } from './api';

/** Mirrors Go's profile.ParseYearMonth: "YYYY-MM", "YYYY", or "" (unset). */
export function parseYearMonth(text: string): YearMonth | null {
  const s = text.trim();
  if (s === '') return { year: 0, month: 0 };
  const m = /^(\d{4})(?:-(\d{2}))?$/.exec(s);
  if (!m) return null;
  const year = Number(m[1]);
  const month = m[2] === undefined ? 0 : Number(m[2]);
  if (year < 1800 || year > 2100 || month > 12 || (m[2] !== undefined && month < 1)) return null;
  return { year, month };
}

export function formatYearMonth(d: YearMonth): string {
  if (d.year === 0 && d.month === 0) return '';
  const y = String(d.year).padStart(4, '0');
  return d.month === 0 ? y : `${y}-${String(d.month).padStart(2, '0')}`;
}

const monthName = new Intl.DateTimeFormat('en', { month: 'short', timeZone: 'UTC' });

/** A date as it reads in a sentence: "Jan 2024", or "2024" with no month (or for years only). */
export function readableYearMonth(d: YearMonth, yearsOnly = false): string {
  if (d.year === 0) return '';
  return d.month === 0 || yearsOnly ? String(d.year) : `${monthName.format(new Date(Date.UTC(2000, d.month - 1)))} ${d.year}`;
}

/** "Jan 2024 to now": whichever ends are known. */
export function readableSpan(start: YearMonth, end: YearMonth, opts: { current?: boolean; yearsOnly?: boolean } = {}): string {
  const last = opts.current ? 'now' : readableYearMonth(end, opts.yearsOnly);
  return [readableYearMonth(start, opts.yearsOnly), last].filter((d) => d !== '').join(' to ');
}
