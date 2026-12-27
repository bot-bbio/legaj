import { describe, expect, it } from 'vitest';

import { formatYearMonth, parseYearMonth, readableSpan, readableYearMonth } from './dates';

describe('R9 year-month dates (A5)', () => {
  it('round-trips without splitting on "-"', () => {
    for (const s of ['1842-01', '1843-09', '2026', '']) {
      const d = parseYearMonth(s);
      expect(d).not.toBeNull();
      if (d) expect(formatYearMonth(d)).toBe(s);
    }
  });

  it('rejects malformed dates', () => {
    for (const s of ['1842-13', '1842-00', '18-01', '1842/01', 'Jan 1842', '1842-01-05', '1799']) {
      expect(parseYearMonth(s), s).toBeNull();
    }
  });
});

describe('R113 dates as a row shows them', () => {
  const jan = { year: 2024, month: 1 };
  const dec = { year: 2025, month: 12 };
  const none = { year: 0, month: 0 };

  it('R113: a month and a year, or just the year', () => {
    expect(readableYearMonth(jan)).toBe('Jan 2024');
    expect(readableYearMonth(dec)).toBe('Dec 2025');
    expect(readableYearMonth({ year: 2024, month: 0 })).toBe('2024');
    expect(readableYearMonth(jan, true)).toBe('2024');
    expect(readableYearMonth(none)).toBe('');
  });

  it('R113: a span shows the ends it knows', () => {
    expect(readableSpan(jan, dec)).toBe('Jan 2024 to Dec 2025');
    expect(readableSpan(jan, none, { current: true })).toBe('Jan 2024 to now');
    expect(readableSpan(jan, dec, { yearsOnly: true })).toBe('2024 to 2025');
    expect(readableSpan(jan, none)).toBe('Jan 2024');
    expect(readableSpan(none, dec)).toBe('Dec 2025');
    expect(readableSpan(none, none)).toBe('');
  });
});
