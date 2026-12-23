// What the first page of an app says of the work of today.
type W = { dueAt?: string; urgency?: number; createdAt: string };
const DAY = 86400000;
const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime();

export type Facts = { all: number; late: number; today: number; /** within the next seven days, today among them */ soon: number };
export function factsOf(work: W[], now = new Date()): Facts {
  const at = (w: W) => (w.dueAt ? new Date(w.dueAt).getTime() : NaN), n = now.getTime(), end = midnight(now);
  return { all: work.length, late: work.filter((w) => at(w) < n).length, today: work.filter((w) => at(w) >= n && at(w) < end).length, soon: work.filter((w) => at(w) >= n && at(w) < end + 6 * DAY).length };
}

/** What to take up first: late before the rest, then what is due soonest, then what came first. */
export function firstOf<T extends W>(work: T[], most: number): T[] {
  const key = (w: W) => (w.dueAt ? new Date(w.dueAt).getTime() : Infinity);
  return [...work].sort((a, b) => key(a) - key(b) || (b.urgency ?? 0) - (a.urgency ?? 0) || a.createdAt.localeCompare(b.createdAt)).slice(0, most);
}

/** The sentence under the greeting, in parts to be translated: [words, number]. */
export function saysToday(f: Facts): "late" | "today" | "some" | "none" { return f.late ? "late" : f.today ? "today" : f.all ? "some" : "none"; }
