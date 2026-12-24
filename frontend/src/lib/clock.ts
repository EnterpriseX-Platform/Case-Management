// Cases the clock opens: the rules of a case type in words, and a new one.
// Days and times are those on the clock of the organisation; nothing here
// turns them into another zone.
import { dt } from "@lowcode/core/format";
import type { Audit } from "./api";
import { locale, t } from "./i18n.ts";

export type ClockWhen = {
  every: "once" | "week" | "month" | "year"; month?: number; /** 31: the last one of a shorter month */ day?: number; /** 0: Sunday */ weekday: number;
  date?: string; at: string; /** on a day off */ shift: "none" | "after" | "before";
};
export type ClockFor = { kind: "one" | "units" | "list"; units?: string[]; list?: string; /** the answer the rows go into */ field?: string; /** the column with the unit of a row */ unitField?: string };
export type ClockRule = {
  /** the server gives it */ id: string; name: string; on: boolean; from?: string; /** the start event, "" for the plain one */ start: string; when: ClockWhen; until?: string;
  /** what was missed */ late: "last" | "all" | "none"; app?: string; title?: string; vars?: Record<string, unknown>; for: ClockFor; /** "": the system */ opener?: string;
};
export type ClockStart = { node: string; name?: string; timer?: boolean; /** the time as it is drawn */ text?: string; /** the same as a rule has it, when it can be read */ when?: ClockWhen | null };
export type ClockSight = { next?: string; last?: string; opened?: number; total?: number; failed?: number; running?: boolean; /** why the next one would fail */ wrong?: string };
export type ClockRow = {
  process: string; processId?: string; rev: number; rules: ClockRule[]; updatedAt?: string; name: string; mayEdit?: boolean; by?: string;
  version?: { no: number; name?: string }; /** the answer that names a case */ titleField?: string; starts?: ClockStart[]; apps?: { key: string; name: string }[]; state?: Record<string, ClockSight>;
};
export type ClockTried = {
  moments: string[]; total: number; version?: { no: number; name?: string }; targets: { code: string; name: string; title: string; left?: string; nobody?: boolean }[];
  error?: string; case?: { id?: string; number: string };
};
export type ClockRun = { id: string; process: string; processId?: string; name: string; rule: string; ruleName?: string; day?: string; at: string; target: string; targetName?: string; state: string; error?: string; tries?: number };

const put = (s: string, v: Record<string, string | number>) => t(s).replace(/\{(\w+)\}/g, (_, k) => String(v[k] ?? ""));
/** Who opened a case, in words; of one the clock opened also by which rule, when its history is there. */
export function openedBy(by: string, name?: string, audit: Audit[] = []): string {
  if (by !== "system:clock") return name || t("The system");
  const rule = (audit.find((a) => a.action === "case.start")?.data?.clock as { name?: string } | undefined)?.name;
  return rule ? `${t("The clock")}: ${rule}` : t("By the clock");
}
const inWords = (y: number, m: number, d: number, o: Intl.DateTimeFormatOptions) => new Date(Date.UTC(y, m, d)).toLocaleDateString(locale(), { ...o, timeZone: "UTC" });

/** The days of the week, Monday first as offices count them; the value is that of a rule. */
export const weekdays = () => [1, 2, 3, 4, 5, 6, 0].map((n) => ({ value: String(n), label: inWords(2023, 0, 1 + n, { weekday: "long" }) })); // 1 January 2023 was a Sunday
export const months = () => Array.from({ length: 12 }, (_, i) => ({ value: String(i + 1), label: inWords(2024, i, 1, { month: "long" }) }));
export const SHIFTS: [ClockWhen["shift"], string][] = [["none", "Same day"], ["after", "Next working day"], ["before", "Working day before"]];

/** "Every year on 1 October at 08:30", and what a day off does to it. */
export function whenWords(w: ClockWhen): string {
  const day = w.day || 1, month = w.month || 1, last = new Date(Date.UTC(2024, month, 0)).getUTCDate(), [y, m, d] = (w.date ?? "").split("-").map(Number);
  const text = w.every === "once" ? (y && m && d ? put("Once, on {day} at {time}", { day: inWords(y, m - 1, d, { day: "numeric", month: "long", year: "numeric" }), time: w.at }) : t("Once"))
    : w.every === "week" ? put("Every week, {day} at {time}", { day: weekdays().find((x) => x.value === String(w.weekday))?.label ?? "", time: w.at })
    : w.every === "month" ? put(day > 30 ? "On the last day of every month at {time}" : "On day {day} of every month at {time}", { day, time: w.at })
    : put("Every year on {day} at {time}", { day: inWords(2024, month - 1, Math.min(day, last), { day: "numeric", month: "long" }), time: w.at });
  return w.shift === "none" ? text : `${text}, ${t(w.shift === "after" ? "on a day off the next working day" : "on a day off the working day before")}`;
}
/** For whom the cases are, in words; list says the name of a list. */
export const forWords = (f: ClockFor, list: (key?: string) => string): string =>
  f.kind === "units" ? `${f.units?.length ?? 0} ${t(f.units?.length === 1 ? "unit" : "units")}` : f.kind === "list" ? `${t("Each row of")} ${list(f.list)}` : t("One case");

/** The soonest next time and the latest last one of all rules; how many were not opened. */
export function sightOf(row: Pick<ClockRow, "rules" | "state">): { next?: string; last?: string; failed: number } {
  const xs = row.rules.map((r) => row.state?.[r.id]).filter((x): x is ClockSight => !!x), sorted = (k: "next" | "last") => xs.map((x) => x[k]).filter((x): x is string => !!x).sort();
  return { next: sorted("next")[0], last: sorted("last").at(-1), failed: xs.reduce((n, x) => n + (x.failed ?? 0), 0) };
}
/** What stands under Next at a rule. */
export const nextWords = (r: Pick<ClockRule, "on">, s?: ClockSight): string =>
  s?.running ? put("{n} of {all} opened", { n: s.opened ?? 0, all: s.total ?? 0 }) : r.on && s?.next ? dt(s.next) : "–";
/** The day of a moment as it was meant, before a day off moved it. */
export const dayWords = (s?: string) => { const [y, m, d] = (s ?? "").split("-").map(Number); return y && m && d ? inWords(y, m - 1, d, { dateStyle: "medium" }) : "–"; };

/** A rule nobody switched on yet; from a timer start of the drawing with its time. */
export const newClock = (s?: ClockStart, name = ""): ClockRule => ({
  id: "", name, on: false, start: s?.node ?? "", when: s?.when ?? { every: "year", month: 10, day: 1, weekday: 1, date: "", at: "08:30", shift: "after" }, late: "last", for: { kind: "one" },
});
/** The timer starts of the drawing no rule begins at. */
export const without = (row: Pick<ClockRow, "rules" | "starts">) => (row.starts ?? []).filter((s) => s.timer && !row.rules.some((r) => r.start === s.node));

/** A list of rules with one of them changed, added (no id yet) or, without next, taken out. */
export const withRule = (rules: ClockRule[], was: ClockRule | undefined, next?: ClockRule): ClockRule[] =>
  !was ? (next ? [...rules, next] : rules) : rules.flatMap((r) => (r.id === was.id ? (next ? [next] : []) : [r]));
