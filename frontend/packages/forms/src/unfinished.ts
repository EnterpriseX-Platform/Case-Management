// What somebody building a form still has to do: conditions without a value,
// and words that are still the ones a new field starts with.
import { openCond, openExpr } from "@lowcode/core/cond";
import { t } from "@lowcode/core/i18n";
import type { Choice, Field, FormPage, Schema } from "@lowcode/core/types";

/** Choices made before they were marked: the same words in either language. */
const FIRST = /^(option [ab]|ตัวเลือก ?(?:ก|ข|a|b|1|2))$/i;
const sampleChoice = (o: Choice) => !!o.sample || (/^option[AB]?$/.test(o.value) && FIRST.test(o.label.trim()));
/** The words of a field nobody has replaced. */
export function samplesOf(f: Field): string[] {
  return [...(f.sample ? [f.label] : []), ...(f.from ? [] : f.options ?? []).filter(sampleChoice).map((o) => o.label), ...(f.columns ?? []).flatMap(samplesOf)];
}
/** The field with these words taken as they are. */
export function keepWords({ sample: _, ...f }: Field): Field {
  return { ...f, ...(f.options ? { options: f.options.map(({ sample: _s, ...o }) => o) } : {}), ...(f.columns ? { columns: f.columns.map(keepWords) } : {}) };
}

export type Left = { field?: string; page?: string; label: string; what: "show" | "lock" | "calc" | "skip" | "sample"; words?: string[] };
const calcs = (f: Field): boolean => openExpr(f.calc) || (f.columns ?? []).some(calcs);
export function unfinished(s: Pick<Schema, "fields" | "pages">): Left[] {
  const of = (f: Field): Left[] => {
    const words = samplesOf(f), x = { field: f.key, label: f.label || f.key };
    return [...(openCond(f.show) || (!f.show && openExpr(f.visibleIf)) ? [{ ...x, what: "show" as const }] : []), ...(openCond(f.lock) ? [{ ...x, what: "lock" as const }] : []),
      ...(calcs(f) ? [{ ...x, what: "calc" as const }] : []), ...(words.length ? [{ ...x, what: "sample" as const, words }] : [])];
  };
  return [...(s.pages ?? []).filter((p: FormPage) => openCond(p.skip)).map((p) => ({ page: p.key, label: p.title, what: "skip" as const })), ...s.fields.flatMap(of)];
}
const WORDS = { show: "The condition for showing it is not finished", lock: "The condition for locking it is not finished", calc: "The calculation is not finished", skip: "The condition for skipping the page is not finished", sample: "Still has the words it started with" };
export const leftWords = (x: Left) => `${t(WORDS[x.what])}${x.words ? `: ${x.words.join(", ")}` : ""}`;
