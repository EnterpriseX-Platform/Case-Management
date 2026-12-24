// The same record three ways: as it was opened, as it stands there now, and as
// the person wants it.
import type { Cell, Column } from "./types";
import { sameCell, type Cells } from "./values.ts";

export type Line = { column: Column; opened: Cell; now: Cell; yours: Cell; /** both changed it: somebody has to look */ both: boolean; /** there is something to choose */ open: boolean };
export type Picks = Record<string, "now" | "yours">;

/** One line for each column that is not everywhere as it was. */
export function linesOf(columns: Column[], opened: Cells, now: Cells, sent: Cells): Line[] {
  return columns.flatMap((c) => {
    const k = c.key, was = opened[k] ?? null, is = k in now ? now[k] : was, mine = k in sent ? sent[k] : was;
    const theirs = !sameCell(c, was, is), own = !sameCell(c, was, mine);
    return theirs || own ? [{ column: c, opened: was, now: is, yours: mine, both: theirs && own, open: own && !sameCell(c, is, mine) }] : [];
  });
}

/** What is chosen at first: whoever alone changed it; where both did, what stands there, so that nothing is overwritten without a hand on it. */
export const firstPicks = (lines: Line[]): Picks => Object.fromEntries(lines.map((l) => [l.column.key, l.open && !l.both ? "yours" : "now"]));

/** What is still to be written after the choice. */
export const chosen = (lines: Line[], picks: Picks): Cells => Object.fromEntries(lines.filter((l) => l.open && picks[l.column.key] === "yours").map((l) => [l.column.key, l.yours]));
