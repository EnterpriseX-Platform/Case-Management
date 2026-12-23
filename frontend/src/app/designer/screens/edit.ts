// What the page editor does to the rows of a page. Nothing here draws.
import type { PageRow, Section, Widget } from "../../../lib/api";

export type Spot = { row: number; col?: number };
export type Moved = { rows: PageRow[]; at: Spot };
const wide = (w: Widget) => w.width || 12;
const swap = <T,>(xs: T[], i: number, x: T[]) => [...xs.slice(0, i), ...x, ...xs.slice(i + 1)];

/** Blocks beside each other share the row when they are wider than it. */
export function share(cols: Widget[]): Widget[] {
  if (cols.reduce((n, c) => n + wide(c), 0) <= 12 || cols.length > 4) return cols;
  return cols.map((c) => ({ ...c, width: 12 / cols.length }));
}
/** What is left of a section takes the room of what went. */
const alone = (cols: Widget[]) => (cols.length === 1 ? [{ ...cols[0], width: 12 }] : cols);

/** Puts a block into a section before place col, or in a section of its own before row. */
export function place(rows: PageRow[], what: { from: { row: number; col: number } } | { block: Widget }, at: Spot): Moved {
  const from = "from" in what ? what.from : undefined, w = "from" in what ? rows[what.from.row]?.cols[what.from.col] : what.block;
  if (!w) return { rows, at };
  // dropped where it is: nothing to do
  if (from && at.row === from.row && (at.col === from.col || at.col === from.col + 1)) return { rows, at: from };
  if (from && at.row === from.row && at.col !== undefined) { // the order changes, the widths stay
    const rest = rows[at.row].cols.filter((_, j) => j !== from.col), col = at.col > from.col ? at.col - 1 : at.col;
    return { rows: swap(rows, at.row, [{ ...rows[at.row], cols: [...rest.slice(0, col), w, ...rest.slice(col)] }]), at: { row: at.row, col } };
  }
  const last = from && rows[from.row].cols.length === 1;
  if (from && last && at.col === undefined) return moveRow(rows, from.row, at.row);
  let n = rows, to = at;
  if (from) n = swap(n, from.row, [{ ...n[from.row], cols: alone(n[from.row].cols.filter((_, j) => j !== from.col)) }]);
  if (to.col === undefined) n = [...n.slice(0, to.row), { ground: "plain", cols: [{ ...w, width: 12 }] }, ...n.slice(to.row)], to = { row: to.row, col: 0 };
  else n = swap(n, to.row, [{ ...n[to.row], cols: share([...n[to.row].cols.slice(0, to.col), w, ...n[to.row].cols.slice(to.col)]) }]);
  if (last) { const gone = n.findIndex((r) => !r.cols.length); if (gone >= 0) { n = swap(n, gone, []); if (gone < to.row) to = { ...to, row: to.row - 1 }; } }
  return { rows: n, at: to };
}

/** Moves a section before the one that stands at `to` now. */
export function moveRow(rows: PageRow[], from: number, to: number): Moved {
  if (to === from || to === from + 1 || !rows[from]) return { rows, at: { row: from } };
  const rest = rows.filter((_, i) => i !== from), i = Math.max(0, Math.min(rest.length, to > from ? to - 1 : to));
  return { rows: [...rest.slice(0, i), rows[from], ...rest.slice(i)], at: { row: i } };
}
export const addRows = (rows: PageRow[], at: number, more: PageRow[]): Moved => ({ rows: [...rows.slice(0, at), ...more, ...rows.slice(at)], at: { row: at } });
export const copyRow = (rows: PageRow[], i: number): Moved => addRows(rows, i + 1, [structuredClone(rows[i])]);
export const dropRow = (rows: PageRow[], i: number): PageRow[] => swap(rows, i, []);
export const setRow = (rows: PageRow[], i: number, p: Partial<Section>): PageRow[] => swap(rows, i, [{ ...rows[i], ...p }]);
export const setBlock = (rows: PageRow[], at: { row: number; col: number }, p: Partial<Widget>): PageRow[] => swap(rows, at.row, [{ ...rows[at.row], cols: swap(rows[at.row].cols, at.col, [{ ...rows[at.row].cols[at.col], ...p }]) }]);
export function copyBlock(rows: PageRow[], at: { row: number; col: number }): Moved {
  const cols = rows[at.row].cols;
  return { rows: swap(rows, at.row, [{ ...rows[at.row], cols: share([...cols.slice(0, at.col + 1), structuredClone(cols[at.col]), ...cols.slice(at.col + 1)]) }]), at: { row: at.row, col: at.col + 1 } };
}
export const dropBlock = (rows: PageRow[], at: { row: number; col: number }): PageRow[] => {
  const cols = rows[at.row].cols.filter((_, j) => j !== at.col);
  return cols.length ? swap(rows, at.row, [{ ...rows[at.row], cols: alone(cols) }]) : dropRow(rows, at.row);
};
/** The width of a block; of two, the other one takes the rest. */
export function setWidth(rows: PageRow[], at: { row: number; col: number }, width: number): PageRow[] {
  const cols = rows[at.row].cols;
  return swap(rows, at.row, [{ ...rows[at.row], cols: cols.map((c, j) => (j === at.col ? { ...c, width } : cols.length === 2 && width < 12 && wide(c) < 12 ? { ...c, width: 12 - width } : c)) }]);
}
/** A page from before there were sections, made into sections; nothing written is changed. */
export const toSections = (rows: PageRow[]): PageRow[] => rows.map((r) => (r.ground || r.width || r.space ? r : { ground: "plain", space: "small", ...r }));

/** Changes one entry of a list, moves it, takes it out. */
export const inList = {
  set: <T,>(xs: T[] = [], i: number, p: Partial<T>) => swap(xs, i, [{ ...xs[i], ...p }]),
  move: <T,>(xs: T[] = [], i: number, by: number) => { const n = xs.slice(), x = n[i + by]; if (x === undefined) return xs; n[i + by] = n[i]; n[i] = x; return n; },
  drop: <T,>(xs: T[] = [], i: number) => xs.filter((_, n) => n !== i),
};
