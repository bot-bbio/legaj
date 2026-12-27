/**
 * Sorting the Pipeline (R111). The table's rows arrive newest first; this
 * puts them in the order the user picked. Rows that tie stay newest first,
 * and a blank company or location goes last whichever way the column runs.
 */
import { fold } from './selection';
import { STAGES } from './stages';

export const SORT_COLUMNS = ['company', 'role', 'location', 'stage', 'added'] as const;
export type SortColumn = (typeof SORT_COLUMNS)[number];

export interface Sort {
  readonly column: SortColumn;
  readonly descending: boolean;
}

export const DEFAULT_SORT: Sort = { column: 'added', descending: true };

interface Sortable {
  company: string;
  role: string;
  location: string;
  stage: string;
  createdAt: string;
}

/** A click on a heading: the same column reverses, another starts its own way (Added newest first). */
export function nextSort(current: Sort, column: SortColumn): Sort {
  if (current.column === column) return { column, descending: !current.descending };
  return { column, descending: column === 'added' };
}

const collator = new Intl.Collator(undefined, { numeric: true });
const RANK = new Map<string, number>(STAGES.map((s, i) => [s.id, i]));

const time = (r: Sortable): number => Date.parse(r.createdAt) || 0;

/** The rows in the picked order, in a new array. Each row's key is worked out once. */
export function sortRows<T extends Sortable>(rows: readonly T[], sort: Sort): T[] {
  const way = sort.descending ? -1 : 1;
  const { column } = sort;
  if (column === 'added') {
    return rows
      .map((row) => ({ row, at: time(row) }))
      .sort((a, b) => way * (a.at - b.at))
      .map((k) => k.row);
  }
  if (column === 'stage') {
    return rows
      .map((row) => ({ row, at: time(row), rank: RANK.get(row.stage) ?? STAGES.length }))
      .sort((a, b) => way * (a.rank - b.rank) || b.at - a.at)
      .map((k) => k.row);
  }
  return rows
    .map((row) => ({ row, at: time(row), text: fold(row[column].trim()) }))
    .sort((a, b) => {
      if ((a.text === '') !== (b.text === '')) return a.text === '' ? 1 : -1;
      return way * collator.compare(a.text, b.text) || b.at - a.at;
    })
    .map((k) => k.row);
}

// ---- The last choice, kept on this PC

const STORAGE_KEY = 'legaj.pipelineSort';

export function saveSort(sort: Sort): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(sort));
  } catch {
    // Storage is off: the next visit starts from the default.
  }
}

/** The remembered choice; anything unreadable is the default. */
export function loadSort(): Sort {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null');
    if (typeof v !== 'object' || v === null || !('column' in v) || !('descending' in v)) return DEFAULT_SORT;
    const column = SORT_COLUMNS.find((c) => c === v.column);
    if (column === undefined || typeof v.descending !== 'boolean') return DEFAULT_SORT;
    return { column, descending: v.descending };
  } catch {
    return DEFAULT_SORT;
  }
}
