// Who is told and when: the messages of a case type and the reminders of a step, in words.
import type { Escalation, Notice, NoticeTo } from "./api";

export type Named = { value: string; label: string };
type Names = { steps: Named[]; stages: Named[]; fields: Named[]; orgs: Named[] };

/** One of a list of people as one word, to choose it from a list. */
export const toValue = (x: NoticeTo) => (x.kind === "requester" ? x.kind : `${x.kind}:${x.value ?? ""}`);
export const fromValue = (v: string, role?: string): NoticeTo => {
  const [kind, ...rest] = v.split(":");
  if (kind === "requester") return { kind };
  return { kind: kind as NoticeTo["kind"], value: rest.join(":"), ...(role && (kind === "org" || kind === "field") ? { role } : {}) };
};

const name = (xs: Named[], v?: string) => xs.find((x) => x.value === v)?.label ?? v ?? "";
/** "Check is approved": when a message goes out. */
export function whenText(n: Notice, x: Names, t: (s: string) => string): string {
  if (n.when === "closed") return t("The case ends");
  if (n.when === "stage") return `${t("The case comes to")} ${name(x.stages, n.stage) || "…"}`;
  const w = { done: "is finished", yes: "is approved", no: "is not approved", back: "sends the work back" }[n.when];
  return `${name(x.steps, n.step) || "…"} ${t(w)}`;
}
export function toText(to: NoticeTo[], x: Names, t: (s: string) => string): string {
  return to.map((p) => (p.kind === "requester" ? t("The requester") : p.kind === "role" ? p.value : p.kind === "org" ? name(x.orgs, p.value)
    : p.kind === "field" ? `${t("Person in")} ${name(x.fields, p.value)}` : `${t("Who did")} ${name(x.steps, p.value)}`)).join(", ");
}
/** What is missing before a message can be kept. */
export const missing = (n: Notice, subject: string): string | undefined =>
  !["stage", "closed"].includes(n.when) && !n.step ? "Choose the step" : n.when === "stage" && !n.stage ? "Choose the stage" : !n.to.length ? "Choose who is told" : !subject.trim() ? "Write what it is about" : undefined;

/** A reminder, not one of the rules that run at the moment itself. */
export const timed = (e: Escalation) => !!(e.wait || e.every);
export const same = (a: Escalation, b: Escalation) => a.at === b.at && !!a.before === !!b.before && (a.wait ?? "") === (b.wait ?? "") && a.do === b.do && (a.target ?? "") === (b.target ?? "");
