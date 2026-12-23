// What changed in a table: which row, which cell, before and after. The same
// pairing of rows as the server uses for its comparisons.
import type { DataFieldDef } from "@lowcode/core/types";
import { type Change, type RowChange, rowName } from "./differences.ts";

type Row = Record<string, unknown>;
const blank = (v: unknown) => v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);
const plain = (v: unknown): string => JSON.stringify(v, (_, x) => (x && typeof x === "object" && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).filter(([, y]) => !blank(y)).sort(([a], [b]) => (a < b ? -1 : 1))) : x)) ?? "";
const same = (a: unknown, b: unknown) => (blank(a) && blank(b)) || plain(a) === plain(b);
const WORDS = ["text", "textarea", "longtext"];

/** Where each old row stands now, -1 when it is gone: the same content first, then what is most alike, then the place. */
export function pairRows(cols: DataFieldDef[], was: Row[], now: Row[]): number[] {
  const to = was.map(() => -1), used = now.map(() => false), text = now.map(plain);
  const take = (i: number, j: number) => { to[i] = j; used[j] = true; };
  was.forEach((r, i) => {
    const x = plain(r); let best = -1;
    now.forEach((_, j) => { if (!used[j] && text[j] === x && (best < 0 || Math.abs(j - i) < Math.abs(best - i))) best = j; });
    if (best >= 0) take(i, best);
  });
  const left = was.map((_, i) => i).filter((i) => to[i] < 0), free = now.map((_, j) => j).filter((j) => !used[j]);
  // a long table that was written anew is not compared line by line with every other line
  const near = left.length * free.length > 40_000 ? [] : left.flatMap((i) => free.map((j) => {
    let like = 0;
    for (const c of cols) if (!blank(was[i][c.key]) && same(was[i][c.key], now[j][c.key])) like += WORDS.includes(c.type) ? 3 : 1; // a name says more than a number that happens to be the same
    return { i, j, like };
  })).filter((p) => p.like > 0).sort((a, b) => b.like - a.like || Math.abs(a.i - a.j) - Math.abs(b.i - b.j));
  for (const p of near) if (to[p.i] < 0 && !used[p.j]) take(p.i, p.j);
  if (was.length === now.length) was.forEach((_, i) => { if (to[i] < 0 && !used[i]) take(i, i); });
  return to;
}

/** Cells that differ; of a table in a row again its rows. */
function cells(cols: DataFieldDef[], a: Row, b: Row): Change[] {
  return cols.filter((c) => !same(a[c.key], b[c.key])).map((c) => ({ field: c, was: a[c.key], now: b[c.key], ...(c.columns?.length ? { rows: rowDiff(c.columns, a[c.key], b[c.key]) } : {}) }));
}

/** The rows that came, went or changed, in the order they stand in; one that is gone where it stood. */
export function rowDiff(cols: DataFieldDef[], was: unknown, now: unknown): RowChange[] {
  const rows = (v: unknown): Row[] => (Array.isArray(v) ? v.map((x) => (x && typeof x === "object" ? (x as Row) : {})) : []);
  const a = rows(was), b = rows(now), to = pairRows(cols, a, b), from = new Map(to.map((j, i) => [j, i] as const).filter(([j]) => j >= 0));
  const out: RowChange[] = [];
  b.forEach((r, j) => {
    const i = from.get(j), cs = cells(cols, i === undefined ? {} : a[i], r);
    if (i === undefined || cs.length) out.push({ no: j + 1, kind: i === undefined ? "added" : "changed", name: rowName(cols, r) || rowName(cols, i === undefined ? r : a[i]), cells: cs });
  });
  a.forEach((r, i) => { if (to[i] < 0) out.push({ no: i + 1, kind: "removed", name: rowName(cols, r), cells: cells(cols, r, {}) }); });
  return out.sort((x, y) => x.no - y.no);
}
