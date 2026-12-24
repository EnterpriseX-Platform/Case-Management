// The table of a list while it is being changed: what was changed, kept by
// code, so searching and turning pages lose nothing.
import type { ListColumn } from "@lowcode/core/lists";

export type ListDef = {
  /** missing from an older server */ id?: string; key: string; name: string; note?: string; columns: ListColumn[]; valid?: "" | "date" | "year"; parent?: string; keepers?: string[]; /** its choices: true for everybody signed in, false only through a form they may open; not said: everybody */ open?: boolean;
  rev: string; count: number; off: number; updatedAt: string; updatedBy?: string;
  parentName?: string; mayKeep: boolean; mayShape: boolean; people?: Record<string, string>;
};
export type Entry = { code: string; label: string; parent?: string; off?: boolean; from?: string; to?: string; values?: Record<string, unknown> };
export type EntryPage = { items: Entry[]; total: number; size: number; parents?: Record<string, string> };
export type RowProblem = { row: number; code?: string; why: { Th: string; En: string } };
export type ListImport = { created: number; updated: number; same: number; refused: RowProblem[]; unknown?: string[]; dry: boolean; list?: ListDef };

export type Fresh = Entry & { id: number };
export type Edits = { was: Record<string, Entry>; now: Record<string, Entry | null>; fresh: Fresh[]; next: number };
export type Change = { was?: Entry; now?: Entry };

export const NONE: Edits = { was: {}, now: {}, fresh: [], next: 1 };
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
/** Without what says nothing, so that typing something and taking it out again is no change. */
const plain = (e: Entry): Entry => {
  const values = Object.fromEntries(Object.entries(e.values ?? {}).filter(([, v]) => v !== undefined && v !== null && v !== "").sort(([a], [b]) => (a < b ? -1 : 1)));
  return { code: e.code, label: e.label, parent: e.parent || undefined, off: e.off || undefined, from: e.from || undefined, to: e.to || undefined, values: Object.keys(values).length ? values : undefined };
};
const drop = <T,>(m: Record<string, T>, k: string) => { const { [k]: _, ...rest } = m; return rest; };

/** Changes an entry that is there; null takes it out. */
export function put(x: Edits, was: Entry, now: Entry | null): Edits {
  const first = x.was[was.code] ?? was;
  if (now && same(plain(first), plain(now))) return { ...x, was: drop(x.was, was.code), now: drop(x.now, was.code) };
  return { ...x, was: { ...x.was, [was.code]: first }, now: { ...x.now, [was.code]: now } };
}
export const back = (x: Edits, code: string): Edits => ({ ...x, was: drop(x.was, code), now: drop(x.now, code) });
export const add = (x: Edits, parent?: string): Edits => ({ ...x, fresh: [{ id: x.next, code: "", label: "", parent }, ...x.fresh], next: x.next + 1 });
export const putFresh = (x: Edits, id: number, now: Entry | null): Edits => ({ ...x, fresh: now ? x.fresh.map((f) => (f.id === id ? { ...now, id } : f)) : x.fresh.filter((f) => f.id !== id) });

/** An added line nobody wrote anything in is not sent. */
const blank = (f: Fresh) => !f.code.trim() && !f.label.trim() && same(plain({ ...f, code: "", label: "", parent: undefined }), plain({ code: "", label: "" }));

/** What is sent, and for each line whose it is: a code, or the number of an added one. The one added first comes first. */
export function changes(x: Edits): { list: Change[]; of: (string | number)[] } {
  const list: Change[] = [], of: (string | number)[] = [];
  for (const [code, now] of Object.entries(x.now)) { list.push({ was: x.was[code], ...(now ? { now: plain(now) } : {}) }); of.push(code); }
  for (const f of [...x.fresh].reverse()) if (!blank(f)) { list.push({ now: plain(f) }); of.push(f.id); }
  return { list, of };
}
export const count = (x: Edits): number => changes(x).list.length;

/** The problems of the server at the line they belong to. */
export const problemsAt = (of: (string | number)[], ps: RowProblem[] | undefined, lang: "th" | "en"): Record<string, string> =>
  Object.fromEntries((ps ?? []).map((p) => [String(typeof of[p.row] === "number" ? `+${of[p.row]}` : of[p.row]), (lang === "th" ? p.why.Th || p.why.En : p.why.En || p.why.Th)]));
