// Choices that come from a list, worked out without the server: what a field
// takes, what a choice fills in, and what it empties. Kept free of the browser
// so it can be tested.
import type { Field } from "./types";

export type Choice = { code: string; label: string; values?: Record<string, unknown> };

/** Whether something that is not among the choices is accepted. Fields for several values always did, until the switch was there. */
export const takesOther = (f: Pick<Field, "type" | "from" | "other">): boolean => f.other ?? (f.type === "multiselect" && !f.from);

/** The codes a field holds: one, or several. */
export const codesOf = (v: unknown): string[] => (typeof v === "string" ? (v ? [v] : []) : typeof v === "number" ? [String(v)] : Array.isArray(v) ? v.filter((x): x is string => typeof x === "string" && !!x) : []);

const empty = (v: unknown) => v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);

/** What a column of an entry becomes in a field of this type; undefined when it does not fit. */
export function fits(v: unknown, type: string): unknown {
  if (empty(v)) return undefined;
  if (type === "number" || type === "money") { const n = Number(v); return isNaN(n) ? undefined : n; }
  if (type === "date") return /^\d{4}-\d{2}-\d{2}$/.test(String(v)) ? v : undefined;
  return String(v);
}
/** Which columns can fill a field of this type. */
export const fillable = (column: string, type: string) => ["text", "textarea"].includes(type) || (["number", "money"].includes(type) && column === "number") || (type === "date" && column === "date");

/** What choosing an entry (or nothing) writes into the other fields. */
export function filled(f: Field, fields: Field[], c?: Choice): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [col, to] of Object.entries(f.from?.fill ?? {})) {
    const target = fields.find((x) => x.key === to);
    if (target) out[to] = fits(c?.values?.[col], target.type);
  }
  return out;
}

/** After `changed` got another value: whatever was chosen because of the old one is taken back, with what it filled in; also in the rows of tables. */
export function follow(fields: Field[], data: Record<string, any>, changed: string, was?: Record<string, any>): Record<string, any> {
  if (was && JSON.stringify(was[changed] ?? null) === JSON.stringify(data[changed] ?? null)) return data; // the same was chosen again
  let out = data;
  for (const f of fields) {
    if (f.key !== changed && f.from?.within === changed && !empty(out[f.key])) {
      out = follow(fields, { ...out, [f.key]: undefined, ...filled(f, fields) }, f.key);
    }
    if (f.type !== "table" || !Array.isArray(out[f.key]) || f.columns?.some((c) => c.key === changed) || !f.columns?.some((c) => c.from?.within === changed)) continue;
    out = { ...out, [f.key]: out[f.key].map((r: Record<string, any>) => follow(f.columns!, r, changed)) };
  }
  return out;
}

/** The fields whose value the choices of `list` can depend on. */
export const parentsFor = (fields: Field[], parent: string | undefined, self?: string): Field[] => (parent ? fields.filter((f) => f.key !== self && f.from?.list === parent) : []);

/** A budget year as it stands on paper (2570), from either calendar. */
export const paperYear = (y: unknown): number | undefined => { const n = Number(y); return n > 0 ? (n > 2400 ? n : n + 543) : undefined; };

/** The first value of a field that takes it from the person, the organisation or the case. */
export function firstOf(f: Pick<Field, "first" | "type">, known: Record<string, string> | undefined, above?: Record<string, any>): unknown {
  if (!f.first) return undefined;
  if (f.first.startsWith("case.data:")) { const v = above?.[f.first.slice(10)]; return v == null || typeof v === "object" ? undefined : typeof v === "string" ? fits(v, f.type) : v; }
  return fits(f.first === "case.number" ? above?.caseNumber : f.first === "case.fiscalYear" ? paperYear(above?.fiscalYear) : known?.[f.first], f.type);
}

/** The fields after one of them got another name inside: what refers to it goes along. */
export function renamed(fields: Field[], was: string, now: string): Field[] {
  if (was === now) return fields;
  const one = (f: Field): Field => {
    const c = f.columns?.map(one);
    if (!f.from) return c ? { ...f, columns: c } : f;
    const fill = f.from.fill && Object.fromEntries(Object.entries(f.from.fill).map(([col, to]) => [col, to === was ? now : to]));
    return { ...f, ...(c ? { columns: c } : {}), from: { ...f.from, within: f.from.within === was ? now : f.from.within, ...(fill ? { fill } : {}) } };
  };
  return fields.map(one);
}

/** What a field loses when it becomes one of another type. */
export const retyped = (f: Field, type: string): Partial<Field> => ({ type,
  ...(["select", "multiselect", "radio"].includes(type) ? {} : { from: undefined, other: undefined }), ...(type === f.type ? {} : { first: undefined, start: undefined }), ...(["text", "textarea"].includes(type) ? {} : { similar: undefined }) });
