// The figures of a tile: what is asked for and how each is written.
import { fieldValue } from "@lowcode/core/format";
import type { Widget } from "./api";

/** The words of a block with the year the app is looked at in: "{year}" in a title or a text. */
export function withYear(w: Widget, year?: string): Widget {
  if (year === undefined) return w;
  const n: Record<string, unknown> = {};
  for (const k of ["title", "titleEn", "text", "textEn"] as const) if (w[k]?.includes("{year}")) n[k] = w[k]!.split("{year}").join(year);
  return Object.keys(n).length ? { ...w, ...n } : w;
}
/** "{first}" in a greeting is the first name of the person, without a title in front of it. */
export const firstName = (name: string) => name.trim().replace(/^((นางสาว|นาย|นาง|น\.ส\.|ดร\.)\s*|(Mr|Mrs|Ms|Miss|Dr)\.?\s+)/i, "").split(/\s+/)[0] ?? "";

/** A greeting with the name in it. Thai words touch each other, a name in Latin letters stands apart from them. */
export const greet = (title: string, name: string) => title.split("{first}").reduce((a, b) => a + (/[\u0E00-\u0E7F]$/.test(a) && /^[A-Za-z]/.test(name) ? " " : "") + name + b);

/** What an answer of a list says of its columns; decimals and unit are those of the field. */
type Column = { key: string; type: string; decimals?: number; unit?: string };
export type ListSums = { total: number; sums?: Record<string, number>; columns?: Column[] };
export type Told = { n: number; text: string; unit?: string };

/** The columns a tile adds up, one question to the server for each; "" only counts. */
export function sumsOf(w: Pick<Widget, "figure" | "also">): string[] {
  const of = Array.from(new Set([w.figure, w.also?.figure].filter((x): x is string => !!x)));
  return of.length ? of : [""];
}

/** One figure of a list in words: the number of cases, or the total of a column as exact as the field says. */
export function figureOf(a: ListSums, figure?: string, decimals?: number): Told {
  if (!figure) return { n: a.total, text: fieldValue(a.total, { type: "number" }) };
  const c = a.columns?.find((x) => x.key === figure), n = a.sums?.[figure] ?? 0;
  return { n, text: fieldValue(n, { type: c?.type === "number" ? "number" : "money", decimals: decimals ?? c?.decimals }), unit: c?.unit || undefined };
}
