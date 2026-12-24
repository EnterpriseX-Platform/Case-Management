// Names of groups and columns of a dashboard in the language of the reader.
import { currentLang, fiscal, locale, t } from "@lowcode/core/i18n";
import { DATES, OTHERS, STATUS, timeOf, TOTAL, type Col, type Dash, type Result, type Widget } from "./model.ts";

/** The dashboard to look at: its words in English where who reads it does. What is changed and saved is the one it came from. */
export function inWords(d: Dash): Dash {
  if (currentLang() !== "en") return d;
  return { ...d, name: d.nameEn || d.name, widgets: (d.widgets ?? []).map((w) => ({ ...w, title: w.titleEn || w.title, text: w.textEn || w.text,
    measures: w.measures?.map((m) => ({ ...m, label: m.labelEn || m.label, format: m.format && { ...m.format, unit: m.format.unit && (m.format.unitEn || m.format.unit) } })) })) };
}

/** The name of a group: a day, week, month, quarter or budget year reads as such. */
export function groupName(by: string | undefined, x: string): string {
  if (x === OTHERS) return t("Others");
  if (x === TOTAL) return t("Total");
  if (by === "status") return t(STATUS.find((o) => o.value === x)?.label ?? x);
  if (by === "sla" || x === "All") return t(x);
  if (x === "—") return t("Not filled in");
  if (x === "true" || x === "false") return t(x === "true" ? "Yes" : "No");
  if (/^\d{4}$/.test(x) && (by === "fiscalYear" || timeOf(by)?.unit === "fiscalYear")) return fiscal(x);
  const q = /^(\d{4})-Q(\d)$/.exec(x);
  if (q) return `${t("Q")}${q[2]}/${fiscal(q[1])}`;
  if (/^\d{4}-\d{2}-\d{2}$/.test(x)) return new Date(x).toLocaleDateString(locale(), { day: "numeric", month: "short" });
  if (/^\d{4}-\d{2}$/.test(x)) return new Date(x + "-01").toLocaleDateString(locale(), { month: "short", year: "2-digit" });
  const w = /^(\d{4})-W(\d{2})$/.exec(x);
  if (w) { // the Monday of an ISO week
    const d = new Date(Date.UTC(Number(w[1]), 0, 4));
    d.setUTCDate(d.getUTCDate() - ((d.getUTCDay() + 6) % 7) + (Number(w[2]) - 1) * 7);
    return d.toLocaleDateString(locale(), { day: "numeric", month: "short", timeZone: "UTC" });
  }
  return x;
}

/** The word for the time compared with. */
export const beforeWord = (w: Widget) => t(w.compareTo === "year" ? "a year before" : "the period before");

const KIND: Record<string, string> = { goal: "Aim", diff: "Difference", change: "Change (%)", share: "Share", total: "Total" };
/** The name of a column after the first. */
export function colName(w: Widget, res: Result, j: number): string {
  const c: Col | undefined = res.cols?.[j];
  if (w.splitBy) return c?.kind ? t(KIND[c.kind] ?? c.kind) : groupName(w.splitBy, res.columns[j + 1]);
  const label = (c && w.measures?.[c.measure]?.label) || res.columns[j + 1];
  return c?.kind === "prev" ? `${label} · ${beforeWord(w)}` : c?.kind ? `${t(KIND[c.kind] ?? c.kind)} · ${label}` : label;
}
/** The word over the groups: a date says which one. */
export const headName = (w: Widget, res?: Pick<Result, "by">): string => { const time = timeOf(w.groupBy), d = time && DATES.find((x) => x.value === time.date); return d ? t(d.label) : res?.by ?? ""; };
/** Said beside the title of a panel whose cases are those of every year: the period of the page does not hold there. */
export const periodNote = (w: Pick<Widget, "type" | "dateField" | "measures">): string => {
  const ms = (w.measures ?? []).filter((m) => m.agg !== "calc"), all = ms.length ? ms.every((m) => (m.dateField || w.dateField) === "any") : w.dateField === "any";
  return all && !["text", "query", "work", "sla"].includes(w.type) ? t("All periods") : "";
};
/** From when to when, as people of the language write dates. */
export const periodName = (from: Date, to: Date): string => [from, to].map((x) => x.toLocaleDateString(locale(), { day: "numeric", month: "short", year: "numeric" })).join(" – ");
