// Starting from an earlier case: small rules the screens share.
import type { AskedField } from "./api";

export type Earlier = { id: string; number: string; title: string; type: string; organization?: string; year: number; used?: boolean };
export type EarlierList = { on: boolean; cases: Earlier[]; more?: boolean };

/** Whether an answer can be copied at all; the server decides the same way. */
export const canCopy = (f: Pick<AskedField, "start" | "type" | "fixed">) => !!f.start && !f.fixed && !["file", "signature", "consent", "display", "section"].includes(f.type);

/** The cases to choose from, by what was typed: number, title or year. */
export function findEarlier(cases: Earlier[], q: string, year: (y: number) => string, max = 50): Earlier[] {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  return cases.filter((c) => { const s = `${c.number} ${c.title} ${year(c.year)}`.toLowerCase(); return words.every((w) => s.includes(w)); }).slice(0, max);
}
