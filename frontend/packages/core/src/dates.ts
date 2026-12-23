// The earliest and the latest day of a date: "today", a day, or "=key",
// another date beside it. The server counts (backend/internal/app/formdates.go);
// here it is said while the date is chosen.
import { fieldValue } from "./format.ts";
import { t } from "./i18n.ts";
import type { Field } from "./types";

type Data = Record<string, unknown>;
export const LIMITS = ["notBefore", "notAfter"] as const;
/** The day of a value, undefined when it is none; days compare as text. */
export const dayOf = (v: unknown): string | undefined => (typeof v === "string" ? /^\d{4}-\d{2}-\d{2}(?=$|T)/.exec(v)?.[0] : undefined);
/** Today where the reader is. */
export const today = (d = new Date()) => new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10);

/** What is wrong with a day, in words. held: the day the case has already; time going by does not make it wrong. */
export function dayError(f: Field, v: unknown, all: Data, beside: Pick<Field, "key" | "label">[], held?: unknown, now = today()): string | undefined {
  const day = dayOf(v);
  if (f.type !== "date" || !day || f.readOnly || f.calc) return;
  for (const k of LIMITS) {
    const x = f[k];
    if (!x || (x === "today" && day === dayOf(held))) continue;
    const other = x.startsWith("=") ? x.slice(1) : undefined, at = other ? dayOf(all[other]) : x === "today" ? now : dayOf(x);
    if (!at || (k === "notBefore" ? day >= at : day <= at)) continue;
    const name = other ? beside.find((y) => y.key === other)?.label : x === "today" ? t("today") : undefined;
    return `${t(k === "notBefore" ? "Must not be before" : "Must not be after")} ${name ? `${name} (${fieldValue(at, { type: "date" })})` : fieldValue(at, { type: "date" })}`;
  }
}
/** The days a calendar offers. */
export function dayRange(f: Field, all: Data): { min?: string; max?: string } {
  const at = (x?: string) => (!x ? undefined : x === "today" ? today() : x.startsWith("=") ? dayOf(all[x.slice(1)]) : dayOf(x));
  return { min: at(f.notBefore), max: at(f.notAfter) };
}
