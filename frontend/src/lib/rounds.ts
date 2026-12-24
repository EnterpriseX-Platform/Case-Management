// The rounds in which a case type takes new cases: what a person is told, and
// how next year's are made from this year's.
import { fiscal, locale, t } from "./i18n.ts";

export type OpenRound = { id: string; name: string; fiscalYear?: number; /** missing from an older server */ from?: string; until: string; lastSend?: string; own?: boolean };
export type RoundState = { open: OpenRound[]; next?: string; opens?: string; closed?: string; message?: string };
export type RoundExcept = { org?: string; user?: string; until: string };
export type Round = { id: string; name: string; fiscalYear?: number; from: string; to: string; lastSend?: string; except?: RoundExcept[] };
export type RoundPlan = { process: string; processId?: string; rev: number; on: boolean; rounds: Round[]; message?: string; days?: number; roles?: string[] };

const DAY = 86_400_000;
export const newRoundId = () => "r" + Math.random().toString(36).slice(2, 12);
const put = (s: string, v: Record<string, string | number>) => t(s).replace(/\{(\w+)\}/g, (_, k) => String(v[k] ?? ""));
const when = (iso: string) => new Date(iso).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" });

export const daysLeft = (until: string, now = Date.now()) => Math.max(0, Math.ceil((new Date(until).getTime() - now) / DAY));

/** What a round says to who wants to open a case: open, soon to close, not yet, over. */
export function roundText(s: RoundState, now = Date.now(), at?: string): { tone: "open" | "last" | "soon" | "closed"; text: string } {
  const r = s.open.find((x) => x.id === at) ?? s.open[0];
  if (r) {
    const n = daysLeft(r.until, now);
    const left = n <= 1 ? t("closes within a day") : put("{n} days left", { n });
    return { tone: n <= 7 ? "last" : "open", text: `${put("Open until {when}", { when: when(r.until) })} · ${left}${r.own ? ` · ${t("a longer time was given to you")}` : ""}` };
  }
  if (s.opens) return { tone: "soon", text: put("Opens on {when}", { when: when(s.opens) }) };
  return { tone: "closed", text: s.closed ? put("Closed since {when}", { when: when(s.closed) }) : t("Closed") };
}

/** The round a new case is opened in: the one its kind of request (o) belongs to, else the one chosen (other). */
export const roundFor = (s: RoundState | undefined, o?: { round?: string }, other?: OpenRound) => (o?.round ? s?.open.find((x) => x.id === o.round) : other);

const day = (ms: number) => new Date(ms).toLocaleDateString(locale(), { dateStyle: "medium" });
/** The days an open round takes new cases on. One that ends at midnight ends with the day before. */
export const roundDays = (r: Pick<OpenRound, "from" | "until">) => put(r.from ? "Taking requests {from} – {to}" : "Taking requests until {to}", { from: r.from ? day(+new Date(r.from)) : "", to: day(+new Date(r.until) - 1) });

/** One year later on the same day and time; 29 February becomes the 28th. */
export function yearOn(iso: string): string {
  const d = new Date(iso), m = d.getMonth();
  d.setFullYear(d.getFullYear() + 1);
  if (d.getMonth() !== m) d.setDate(0);
  return d.toISOString();
}

/** A name with its year moved on: "คำขอปี 2570" becomes "คำขอปี 2571". */
export const nameOn = (name: string) => name.replace(/(?<!\d)(2[45]\d\d|20\d\d)(?!\d)/g, (y) => String(Number(y) + 1));

/** The rounds of the latest year once more, a year later. Exceptions were given for that year only. */
export function repeatRounds(rs: Round[], newId: () => string): Round[] {
  if (!rs.length) return [];
  const yearOf = (r: Round) => r.fiscalYear ?? new Date(r.from).getFullYear();
  const last = Math.max(...rs.map(yearOf));
  return rs.filter((r) => yearOf(r) === last).map((r) => ({
    id: newId(), name: nameOn(r.name), from: yearOn(r.from), to: yearOn(r.to),
    ...(r.fiscalYear ? { fiscalYear: r.fiscalYear + 1 } : {}), ...(r.lastSend ? { lastSend: yearOn(r.lastSend) } : {}),
  }));
}

/** What is still wrong with a round, in words (undefined: nothing). */
export function roundWrong(r: Round): string | undefined {
  if (!r.name.trim()) return t("Give the round a name");
  if (!r.from || !r.to) return t("Say when it opens and when it closes");
  if (new Date(r.to) <= new Date(r.from)) return t("It has to close after it opens");
  if (r.lastSend && new Date(r.lastSend) < new Date(r.to)) return t("The last moment to send in cannot be before it closes");
  for (const x of r.except ?? []) {
    if (!x.org && !x.user) return t("Choose who has a longer time");
    if (!x.until || new Date(x.until) <= new Date(r.to)) return t("A longer time has to end after the round closes");
  }
  return undefined;
}

export const roundYear = (r: { fiscalYear?: number }) => (r.fiscalYear ? fiscal(r.fiscalYear) : "–");
