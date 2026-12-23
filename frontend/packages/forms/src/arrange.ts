// How the questions of a form are laid out: on one page in parts, step by
// step, or with a summary beside them that stays in view. The form itself is
// the same; only who draws it changes.
import type { Field, FormPage, Schema } from "@lowcode/core/types";
import { isNumber, totalText } from "@lowcode/core/numbers";

export type Layout = NonNullable<Schema["layout"]>;
/** The layout of a form: its own choice, else that of the look around it. */
export const layoutOf = (own?: string, usual?: string): Layout => ([own, usual].find((x) => x === "sections" || x === "steps" || x === "aside") ?? "sections") as Layout;

export const START = "_start"; // the questions before the first heading
export type Arranged = { fields: Field[]; pages?: FormPage[]; /** the pages were made here, out of the headings */ made?: boolean; /** what stood under the heading of a page */ helps?: Record<string, string> };

/** Step by step: every heading becomes a page of its own, unless the form has pages already. */
export function arrange(fields: Field[], pages: FormPage[] | undefined, layout: Layout): Arranged {
  if (layout !== "steps" || (pages?.length ?? 0) > 1) return { fields, pages };
  const out: FormPage[] = [], put: Field[] = [], helps: Record<string, string> = {};
  let at = "";
  for (const f of fields) {
    if (f.type === "section" && f.label) { at = f.key; out.push({ key: at, title: f.label }); if (f.help) helps[at] = f.help; continue; }
    if (!at) { at = START; out.push({ key: START, title: "" }); }
    put.push({ ...f, page: at });
  }
  return out.length > 1 ? { fields: put, pages: out, made: true, helps } : { fields, pages };
}

/** Pages that have something on them now. */
export const alive = (a: Arranged, shown: (f: Field) => boolean): FormPage[] | undefined =>
  (a.made ? a.pages!.filter((p) => a.fields.some((f) => f.page === p.key && shown(f))) : a.pages);

export type Line = { key: string; field: string; label: string; text: string; main?: boolean };
const amount = (f: Field, n: number) => totalText({ ...f, type: "money" }, n);

/** What a form comes to so far: the totals of its tables, what is worked out, and its amounts. The one that counts is marked. */
export function summary(fields: Field[], data: Record<string, unknown>, shown: (f: Field) => boolean, most = 6): Line[] {
  const out: (Line & { rank: number })[] = [];
  for (const f of fields) {
    if (!shown(f)) continue;
    if (f.type === "table" && Array.isArray(data[f.key])) {
      const rows = data[f.key] as Record<string, unknown>[], cols = (f.columns ?? []).filter((c) => c.total && isNumber(c));
      for (const c of cols) out.push({ key: `${f.key}.${c.key}`, field: f.key, label: cols.length > 1 ? `${f.label}: ${c.label}` : f.label, text: totalText(c, rows.reduce((n, r) => n + (Number(r?.[c.key]) || 0), 0)) + (c.unit ? ` ${c.unit}` : ""), rank: 2 });
    } else if (typeof data[f.key] === "number" && (f.calc || f.type === "money" || (f.type === "display" && isNumber(f)))) {
      out.push({ key: f.key, field: f.key, label: f.label, text: amount(f, data[f.key] as number) + (f.unit ? ` ${f.unit}` : ""), rank: f.calc || f.type === "display" ? 3 : 1 });
    }
  }
  // the last figure that was worked out stands for the whole; a total of a table when there is none
  const top = out.reduce((a, x) => (x.rank >= a ? x.rank : a), 0), main = top > 1 ? out.filter((x) => x.rank === top).at(-1) : out.length === 1 ? out[0] : undefined;
  const rest = out.filter((x) => x !== main).slice(0, most - (main ? 1 : 0));
  return [...rest, ...(main ? [main] : [])].map(({ rank: _, ...x }) => (x.key === main?.key ? { ...x, main: true } : x));
}
