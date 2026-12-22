/** One thing a Pipeline row can do, as its actions list it (R48). */
export interface RowAction {
  readonly label: string;
  readonly run: () => void;
}
