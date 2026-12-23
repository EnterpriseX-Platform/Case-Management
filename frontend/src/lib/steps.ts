// Settings of a step in words, and the letters that issue themselves when it
// ends. Used where stages are designed.
import type { AutoLetter, DoerRole, Form, LCStep, LetterDef, Repeat } from "./api";
import { t } from "./i18n.ts";
import type { Field, Schema } from "@lowcode/core/types";
import { rekey } from "@lowcode/forms/formcopy";

export const REPEAT: Repeat = { every: 3, unit: "month", times: 4, first: "later" };
export const UNITS: [Repeat["unit"], string][] = [["day", "days"], ["week", "weeks"], ["month", "months"]];

/** "every 3 months, 4 times" */
export const repeatWords = (r: Repeat): string => `${t("every")} ${r.every} ${t(UNITS.find(([u]) => u === r.unit)![1])} ${r.times} ${t("times")}`;

/** What keeps it from being saved. */
export function badRepeat(r: Repeat): string | undefined {
  if (!(Number.isInteger(r.every) && r.every >= 1 && r.every <= 120)) return "Say how much time is between two rounds, from 1 to 120";
  if (!(Number.isInteger(r.times) && r.times >= 1 && r.times <= 60)) return "Say how many rounds there are, from 1 to 60";
  if (r.within !== undefined && !(Number.isInteger(r.within) && r.within >= 1)) return "Say within how many days, or leave it empty";
}

/** The days the rounds open when the case comes here on a given day; the end of a month stays the end of a month. */
export function openDays(r: Repeat, from: Date): Date[] {
  return Array.from({ length: Math.min(r.times, 60) }, (_, i) => {
    const n = (r.first === "later" ? i + 1 : i) * r.every, d = new Date(from.getFullYear(), from.getMonth(), from.getDate());
    if (r.unit !== "month") { d.setDate(d.getDate() + n * (r.unit === "week" ? 7 : 1)); return d; }
    const last = new Date(d.getFullYear(), d.getMonth() + n + 1, 0).getDate();
    return new Date(d.getFullYear(), d.getMonth() + n, Math.min(d.getDate(), last));
  });
}

/** What a step asks the person who does it: one doer, no rows, no group. */
export const mayRepeat = (s: LCStep) => s.kind === "task" && !s.group && !s.multi;

export const REQUESTER = "@requester";
/** Who can do a step, as choices: who opened the case first, then roles by their names. */
export function doerOptions(roles: DoerRole[], used: string[] = [], requester = true): { value: string; label: string; hint?: string }[] {
  const seen = new Set(roles.map((r) => r.key));
  const twice = (n: string) => roles.filter((r) => r.name === n).length > 1;
  return [...(requester ? [{ value: REQUESTER, label: t("Who opened the case") }] : []),
    ...roles.map((r) => ({ value: r.key, label: r.name || r.key, hint: r.apps?.length ? `${t("Role in the app")} ${r.apps.map((a) => a.name).join(", ")}` : twice(r.name) ? r.key : undefined })),
    ...[...new Set(used)].filter((k) => k && !seen.has(k) && !k.startsWith("queue:")).sort().map((k) => ({ value: k, label: k }))];
}
export const doerName = (roles: DoerRole[] | undefined, k?: string) => (k && roles?.find((r) => r.key === k)?.name) || k || "";

export type AtStep = { letter: LetterDef; auto: AutoLetter; /** its place among the times of the letter */ i: number };
/** The letters that issue themselves when a step ends. */
export const lettersAt = (letters: LetterDef[] | undefined, node: string): AtStep[] =>
  (letters ?? []).flatMap((letter) => (letter.auto ?? []).map((auto, i) => ({ letter, auto, i })).filter((x) => x.auto.step === node));

/** The letters with one such time added, changed or (without auto) taken out. */
export function withAuto(letters: LetterDef[], key: string, i: number | undefined, auto?: AutoLetter): LetterDef[] {
  return letters.map((l) => {
    if (l.key !== key) return l;
    const at = l.auto ?? [], next = i === undefined ? (auto ? [...at, auto] : at) : auto ? at.map((x, j) => (j === i ? auto : x)) : at.filter((_, j) => j !== i);
    const { auto: _, ...rest } = l;
    return next.length ? { ...rest, auto: next } : rest;
  });
}

/** The box for the words of who decides, with a name no other step uses. */
export const commentField = (node: string): Field => ({ key: `${node}_comment`, label: t("Comment"), type: "textarea" });

const WORDS = ["text", "textarea"];
/** The texts of a form that belong to who decides: no other step but a decision asks them, and the case data does not know them. */
export const decidersWords = (form: Form, ofRequest: Set<string>) => form.schema.fields.filter((f) => WORDS.includes(f.type) && !f.same && !ofRequest.has(f.key)).map((f) => f.key);

/** A form for this step alone: what is said here gets names of its own; all else still shows the values of the case. */
export function ownForm(form: Form, node: string, ofRequest: Set<string>): Schema {
  const mine = decidersWords(form, ofRequest), taken = new Set(form.schema.fields.map((f) => f.key));
  return mine.reduce((s, k) => { let to = `${node}_${k}`, n = 2; while (taken.has(to)) to = `${node}_${k}${n++}`; taken.add(to); return rekey(s, k, to); }, form.schema);
}
