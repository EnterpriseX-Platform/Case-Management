// What a system outside answered, in words. The server says a name for the
// outcome and a code; both stand in backend/internal/app/datawords.go too.
import { dt } from "@lowcode/core/format";
import { locale, t } from "@lowcode/core/i18n";
import type { FieldFault, Outcome } from "./types";

/** A sentence with its names filled in; what nobody gave stays empty. */
export const fill = (s: string, of: Record<string, string | undefined>) => s.replace(/\{(\w+)\}/g, (_, k: string) => of[k] ?? "");

const BOTH: Record<string, string> = {
  changed: "Somebody changed this record while you had it open. Nothing was saved yet.",
  gone: "This record is not there any more, or it is not yours to see.",
  busy: "Many people are using this just now. Try again in a moment.",
  paused: "Paused until {until}, because {system} did not answer.",
  broken: "The connection to {system} has to be put right. The administrator can see why. Reference {reference}",
  off: "This is switched off at the moment.",
  waits: "This starts once a second person has approved it.",
  profile: "Your profile lacks what this needs: {what}. Ask an administrator.",
};
const READ: Record<string, string> = {
  unreachable: "{system} does not answer.",
  slow: "{system} took too long.",
};
const WRITE: Record<string, string> = {
  done: "Saved {time}",
  check: "Some answers need a look. Nothing was sent.",
  refused: "{system} did not accept this. Nothing was saved.",
  twice: "You sent the same at {time}.",
  unreachable: "Not saved: {system} does not answer.",
  slow: "Not saved: {system} took too long.",
  notsaved: "It was not saved. You can send it again.",
  unknown: "We do not know whether this was saved. Look before you enter it again.",
  rehearsed: "Everything passed the checks. Nothing is saved from a preview.",
};
/** Said of one answer in a form. */
const FIELD: Record<string, string> = {
  needed: "Fill this in",
  "not-number": "Must be a number",
  "too-exact": "At most {decimals} decimals",
  "too-small": "Must be at least {min}",
  "too-big": "Must be at most {max}",
  "too-large-number": "The number is too large",
  "too-long": "At most {max} characters",
  "not-date": "This is not a date",
  "not-time": "This is not a date with a time",
  "not-choice": "Choose one of the list",
  "wrong-form": "This is not in the right form",
  unique: "Another record has this already",
  "not-there": "{system} does not know this value",
  "not-allowed": "{system} does not allow this value",
};
/** Said instead of the sentence of the outcome. */
const PLAIN: Record<string, string> = {
  "still-used": "It is still used in other records and cannot be removed.",
  "not-now": "This is no longer possible: the record has changed.",
  "not-yours": "You may not give this record to another unit.",
  "too-large": "The answer was too large. Narrow it down with a filter.",
  locked: "Somebody is changing this right now.",
  underway: "This is still being sent.",
  nothing: "Nothing was different.",
};
/** For administrators and builders: why a connection does not work. */
const REASON: Record<string, string> = {
  allow: "This server may not call {host}. Ask whoever runs it to add {host} to CM_SOURCE_ALLOW.",
  private: "{host} leads to an inside address. Its range must be named in CM_SOURCE_ALLOW.",
  never: "This address may never be called.",
  name: "This name is not known.",
  connect: "No answer from this address: check the port, and whether a firewall is between.",
  tls: "The certificate does not belong to this address, or nobody trusted signed it.",
  "sign-in": "It answered, but refused this account or password.",
  database: "It answered, but this database is not there.",
  "no-secret": "The password has to be typed again.",
  rights: "The account may not do this over there.",
  "read-only": "It accepts no changes at the moment.",
  "other-shape": "The table or answer is not as it was when it was linked.",
  "key-twice": "Two records have the same key.",
  "rows-ignored": "It gave rows that were not asked for. The answer was dropped.",
  superuser: "This account may do more than the apps need. Ask for one with only the rights granted here.",
  owner: "This account may do more than the apps need. Ask for one with only the rights granted here.",
  "may-write": "This account may write, but no app may.",
  old: "PostgreSQL 13 or newer is needed.",
  "not-open": "This table is not open to the app for what it does with it. An administrator opens it.",
};
const SAVED = "It was saved.", OPEN = "We do not know whether it was saved.";

/** Every English sentence an outcome or a code can be said with; for the test that wants Thai for each. */
export const sentencesOf = (name: string): string[] => [BOTH[name], READ[name], WRITE[name], FIELD[name], PLAIN[name], REASON[name], ...(name === "twice" ? [SAVED, OPEN] : []), ...(name === "profile" ? ["a unit"] : [])].filter(Boolean);

/** A time of today by its hour, any other with its day. */
export function clock(at?: string): string {
  const d = new Date(at ?? "");
  if (isNaN(d.getTime())) return "";
  return d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" }) : dt(at);
}

/** The code of a trouble, for who can put it right; "" when it says nothing they know. */
export const reasonText = (code?: string, args: Record<string, string | undefined> = {}) => { const s = code ? REASON[code] ?? PLAIN[code] : undefined; return s ? fill(t(s), args) : ""; };

/** What is wrong with one answer. */
export const faultText = (f: Pick<FieldFault, "code" | "args">, system: string) => fill(t(FIELD[f.code] ?? FIELD["wrong-form"]), { system, ...f.args });

/** What became of reading (or writing), in one or two sentences. */
export function outcomeText(a: Outcome & { state?: string }, system: string, write = false): string {
  const own = a.code ? PLAIN[a.code] : undefined;
  if (own) return t(own);
  const x = a.args ?? {}, what = x.what === "org" ? t("a unit") : x.name || x.what || "";
  const s = (write ? WRITE[a.outcome] : READ[a.outcome]) ?? BOTH[a.outcome] ?? WRITE[a.outcome] ?? BOTH.broken;
  const text = fill(t(s), { system, time: clock(a.at), until: clock(a.until), reference: a.reference, ...x, what });
  return a.outcome === "twice" ? `${text} ${t(a.state === "done" ? SAVED : OPEN)}` : text;
}
/** Whether the sentence of an outcome names the reference itself. */
export const namesReference = (a: Outcome) => !PLAIN[a.code ?? ""] && !(a.outcome in READ) && !(a.outcome in WRITE) && (BOTH[a.outcome] ?? BOTH.broken).includes("{reference}");
