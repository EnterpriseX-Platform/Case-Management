// Calendars of activities (backend internal/app/activities.go). Days are
// yyyy-mm-dd and counted without the time of day.
import type { FileRef } from "./api";

export type Group = { key: string; name: string };
export type Plan = { id: string; name: string; about?: string; groups: Group[]; read?: string[]; edit?: string[]; rev: number; mayEdit?: boolean; mayManage?: boolean };
export type Plans = { calendars: Plan[]; mayAdd: boolean };
export type Activity = { id: string; plan: string; title: string; group?: string; from: string; to: string; org?: string; status?: "" | "doing" | "done" | "cancelled"; note?: string; files?: FileRef[]; process?: string; rev: number };
export type Imported = { add: number; change: number; same: number; problems: { row: number; what: string }[] };

export const STATES: { value: string; label: string }[] = [{ value: "", label: "As planned" }, { value: "doing", label: "Under way" }, { value: "done", label: "Finished" }, { value: "cancelled", label: "Called off" }];
export const isLate = (a: Pick<Activity, "to" | "status">, today: string) => a.to < today && a.status !== "done" && a.status !== "cancelled";

const day = 86_400_000, at = (d: string) => Date.parse(d + "T00:00:00Z"), iso = (n: number) => new Date(n).toISOString().slice(0, 10);
export const todayOf = (d = new Date()) => iso(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
export const daysBetween = (a: string, b: string) => Math.round((at(b) - at(a)) / day);
/** The budget year a day is in; it starts on 1 October. */
export const yearOf = (d: string) => Number(d.slice(0, 4)) + (Number(d.slice(5, 7)) >= 10 ? 1 : 0);
export const yearSpan = (y: number) => ({ from: `${y - 1}-10-01`, to: `${y}-09-30` });
export const inSpan = (a: Pick<Activity, "from" | "to">, s: { from: string; to: string }) => a.from <= s.to && a.to >= s.from;

/** The weeks of a month (yyyy-mm), from Sunday, with the days around it. */
export function weeksOf(month: string): string[][] {
  const first = at(month + "-01"), start = first - new Date(first).getUTCDay() * day;
  const out: string[][] = [];
  for (let d = start; out.length < 6 && (d === start || iso(d).slice(0, 7) <= month); d += 7 * day) out.push(Array.from({ length: 7 }, (_, i) => iso(d + i * day)));
  return out;
}
export function moveMonth(month: string, n: number): string {
  const [y, m] = month.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 7);
}
export const monthsOf = (y: number) => Array.from({ length: 12 }, (_, i) => moveMonth(`${y - 1}-10`, i));

/** Where a bar stands in a span of days, in percent; what lies outside is cut off. */
export function bar(a: Pick<Activity, "from" | "to">, s: { from: string; to: string }): { left: number; width: number } {
  const all = daysBetween(s.from, s.to) + 1, from = Math.max(0, daysBetween(s.from, a.from)), to = Math.min(all, daysBetween(s.from, a.to) + 1);
  return { left: (from / all) * 100, width: (Math.max(0, to - from) / all) * 100 };
}
/** When it is, seen from today: days until it begins, 0 while it goes on. */
export const daysLeft = (a: Pick<Activity, "from">, today: string) => Math.max(0, daysBetween(today, a.from));
