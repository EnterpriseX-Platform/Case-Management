// Names of groups and columns of a dashboard in the language of the reader.
import { fiscal, locale, t } from "../../lib/i18n.ts";
import { STATUS, timeOf, type Col, type Result, type Widget } from "./model.ts";

/** The name of a group: a day, week, month, quarter or budget year reads as such. */
export function groupName(by: string | undefined, x: string): string {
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

/** The name of a column after the first. */
export function colName(w: Widget, res: Result, j: number): string {
  const c: Col | undefined = res.cols?.[j];
  if (w.splitBy) return groupName(w.splitBy, res.columns[j + 1]);
  const label = (c && w.measures?.[c.measure]?.label) || res.columns[j + 1];
  return c?.kind === "prev" ? `${label} · ${beforeWord(w)}` : c?.kind === "goal" ? `${t("Aim")} · ${label}` : label;
}
