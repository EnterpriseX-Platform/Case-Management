// Dates as people say them: "in 3 days", "2 days late", "today".
import { locale, t } from "./i18n.ts";

const DAY = 86400000;
const noon = (d: Date) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()); // days are counted by the calendar, not by 24 hours

/** Whole days from now until a time; under zero when it has passed. */
export const daysTo = (iso: string, now = new Date()) => Math.round((noon(new Date(iso)) - noon(now)) / DAY);

/** How far a due time is, in words. */
export function dueWords(iso: string, now = new Date()): { text: string; tone: "late" | "soon" | "" } {
  const ms = new Date(iso).getTime() - now.getTime(), d = daysTo(iso, now), f = new Intl.RelativeTimeFormat(locale(), { numeric: "auto" });
  if (ms < 0) return { text: d === 0 ? t("Late since today") : `${t("Late by")} ${-d} ${t(d === -1 ? "day" : "days")}`, tone: "late" };
  if (d === 0) { const h = Math.floor(ms / 3600000); return { text: h ? f.format(h, "hour") : t("Within the hour"), tone: "soon" }; }
  return { text: d < 60 ? f.format(d, "day") : f.format(Math.round(d / 30), "month"), tone: d <= 1 ? "soon" : "" };
}

/** The heading of a day in a history: today, yesterday, else the date. */
export function dayHead(iso: string, now = new Date()): string {
  const d = daysTo(iso, now);
  if (d === 0) return t("Today");
  if (d === -1) return t("Yesterday");
  return new Date(iso).toLocaleDateString(locale(), { day: "numeric", month: "long", year: "numeric" });
}
export const hour = (iso: string) => new Date(iso).toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" });
