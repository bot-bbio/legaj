import { beforeEach, describe, expect, it, vi } from 'vitest';

import { DEFAULT_SORT, loadSort, nextSort, saveSort, sortRows, type Sort, type SortColumn } from './sortRows';

interface Row {
  id: number;
  company: string;
  role: string;
  location: string;
  stage: string;
  createdAt: string;
}
const row = (id: number, over: Partial<Row> = {}): Row => ({
  id,
  company: 'Acme',
  role: 'Analyst',
  location: 'Oslo',
  stage: 'lead',
  createdAt: `2026-11-${String(id).padStart(2, '0')}T09:00:00Z`,
  ...over,
});
const order = (rows: Row[], column: SortColumn, descending = false): number[] =>
  sortRows(rows, { column, descending }).map((r) => r.id);

describe('R111 sortRows', () => {
  it.each(['company', 'role', 'location'] as const)('R111: %s sorts both ways, ignoring case and accents', (column) => {
    const rows = [row(1, { [column]: 'zeta' }), row(2, { [column]: 'Émile' }), row(3, { [column]: 'eagle' }), row(4, { [column]: 'Łódź' }), row(5, { [column]: 'FABRIKAM' })];
    expect(order(rows, column)).toEqual([3, 2, 5, 4, 1]);
    expect(order(rows, column, true)).toEqual([1, 4, 5, 2, 3]);
  });

  it('R111: numbers inside names count as numbers', () => {
    expect(order([row(1, { company: 'Unit 10' }), row(2, { company: 'Unit 9' })], 'company')).toEqual([2, 1]);
  });

  it('R111: blanks go last both ways', () => {
    const rows = [row(1, { company: '' }), row(2, { company: 'B' }), row(3, { company: '  ' }), row(4, { company: 'A' })];
    expect(order(rows, 'company')).toEqual([4, 2, 3, 1]);
    expect(order(rows, 'company', true)).toEqual([2, 4, 3, 1]);
  });

  it('R111: stage sorts in pipeline order, not by name', () => {
    const stages = ['ghosted', 'offer', 'lead', 'withdrawn', 'applied', 'rejected', 'interviewing', 'ready'];
    const rows = stages.map((stage, i) => row(i + 1, { stage }));
    const names = (d: boolean): string[] => sortRows(rows, { column: 'stage', descending: d }).map((r) => r.stage);
    const pipeline = ['lead', 'ready', 'applied', 'interviewing', 'offer', 'rejected', 'withdrawn', 'ghosted'];
    expect(names(false)).toEqual(pipeline);
    expect(names(true)).toEqual([...pipeline].reverse());
  });

  it('R111: added sorts by time, whatever the fraction of a second looks like', () => {
    const rows = [
      row(1, { createdAt: '2026-11-01T09:00:00.5Z' }),
      row(2, { createdAt: '2026-11-01T09:00:00Z' }),
      row(3, { createdAt: '2026-11-01T09:00:00.123456789Z' }),
    ];
    expect(order(rows, 'added')).toEqual([2, 3, 1]);
    expect(order(rows, 'added', true)).toEqual([1, 3, 2]);
  });

  it.each(['company', 'stage'] as const)('R111: rows that tie on %s are newest first, both ways', (column) => {
    const rows = [row(1), row(3), row(2)];
    expect(order(rows, column)).toEqual([3, 2, 1]);
    expect(order(rows, column, true)).toEqual([3, 2, 1]);
  });

  it('R111: rows added at the same moment keep the order they came in', () => {
    const at = '2026-11-01T09:00:00Z';
    const rows = [row(9, { createdAt: at }), row(4, { createdAt: at }), row(7, { createdAt: at })];
    for (const column of ['company', 'stage', 'added'] as const) expect(order(rows, column, true)).toEqual([9, 4, 7]);
  });

  it("R111: the rows it's given stay as they were", () => {
    const rows = [row(2), row(1)];
    sortRows(rows, { column: 'added', descending: false });
    expect(rows.map((r) => r.id)).toEqual([2, 1]);
  });
});

describe('R111 nextSort', () => {
  it('R111: a new column starts A to Z, Added newest first; the same column reverses', () => {
    expect(DEFAULT_SORT).toEqual({ column: 'added', descending: true });
    expect(nextSort(DEFAULT_SORT, 'company')).toEqual({ column: 'company', descending: false });
    expect(nextSort({ column: 'company', descending: false }, 'company')).toEqual({ column: 'company', descending: true });
    expect(nextSort({ column: 'company', descending: true }, 'stage')).toEqual({ column: 'stage', descending: false });
    expect(nextSort({ column: 'stage', descending: false }, 'added')).toEqual({ column: 'added', descending: true });
    expect(nextSort(DEFAULT_SORT, 'added')).toEqual({ column: 'added', descending: false });
  });
});

describe('R111 the remembered choice', () => {
  beforeEach(() => localStorage.clear());

  it('R111: comes back as it was saved', () => {
    const picked: Sort = { column: 'location', descending: true };
    saveSort(picked);
    expect(loadSort()).toEqual(picked);
  });

  it.each(['', '{', 'null', '7', '{"column":"notes","descending":true}', '{"column":"role"}', '{"column":"role","descending":"yes"}'])(
    'R111: %j is the default',
    (stored) => {
      localStorage.setItem('legaj.pipelineSort', stored);
      expect(loadSort()).toEqual(DEFAULT_SORT);
    },
  );

  it('R111: storage that refuses is the default, and never an error', () => {
    const get = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage off');
    });
    const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage off');
    });
    try {
      expect(() => saveSort({ column: 'role', descending: false })).not.toThrow();
      expect(loadSort()).toEqual(DEFAULT_SORT);
    } finally {
      get.mockRestore();
      set.mockRestore();
    }
  });
});
