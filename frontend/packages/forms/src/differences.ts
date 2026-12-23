// What the server tells about points to correct, copies and changes.
import type { DataFieldDef } from "@lowcode/core/types";

/** One question that was answered differently; of a table only the rows that differ. */
export type Change = { field: DataFieldDef; was?: unknown; now?: unknown; rows?: RowChange[]; masked?: boolean };
export type RowChange = { no: number; kind: "added" | "removed" | "changed"; name?: string; cells: Change[] };

/** A question, or a row (from 1) of a table, that has to be changed. */
export type Point = { id: string; field: string; row?: number; label: string; note: string; done?: boolean; change?: Change; same?: boolean; gone?: boolean };
/** A point that is being marked; row from 0 as the server counts. */
export type Mark = { field: string; row?: number; note: string };

/** What a row of a table is called: its first text. */
export const rowName = (cols: { key: string; type: string }[] | undefined, r: Record<string, unknown> | undefined): string => {
  for (const c of cols ?? []) if (["text", "textarea", "longtext"].includes(c.type) && typeof r?.[c.key] === "string" && (r[c.key] as string).trim()) return r[c.key] as string;
  return "";
};

/** Marks a question or takes the mark away again. */
export const toggleMark = (ms: Mark[], field: string, row?: number): Mark[] =>
  ms.some((m) => m.field === field && m.row === row) ? ms.filter((m) => !(m.field === field && m.row === row)) : [...ms, { field, row, note: "" }];

/** The reason of sending back only repeats what stands beside the points. */
export const repeats = (note: string, ps: { note: string }[]): boolean => {
  const said = new Set(ps.map((p) => p.note));
  return ps.length > 0 && note === [...said].join("; ");
};

/** One line of a comparison: what it is about, before and after. */
export type Line = { label: string; row?: number; name?: string; kind?: RowChange["kind"]; field?: DataFieldDef; was?: unknown; now?: unknown; masked?: boolean; cells?: Change[] };
/** Changes as lines of a table: a row that came or went is one line, a changed row has a line for each cell. */
export function lines(cs: Change[]): Line[] {
  return cs.flatMap((c): Line[] => !c.rows ? [{ label: c.field.label, field: c.field, was: c.was, now: c.now, masked: c.masked }]
    : c.rows.flatMap((r): Line[] => r.kind !== "changed" ? [{ label: c.field.label, row: r.no, name: r.name, kind: r.kind, cells: r.cells }]
      : lines(r.cells).map((x) => ({ ...x, label: `${c.field.label} · ${x.label}`, row: r.no, name: r.name, kind: x.kind ?? r.kind }))));
}
