// What keeps a version from running, in words, and where it is put right. The
// server finds it (GET /api/versions/{id}/problems, or a refused submit) and
// names it by a code; the step is the id it has in the flow.
import { t } from "./i18n.ts";
import { listError } from "./listerrors.ts";

export type Problem = { level: "error" | "warning"; code: string; node?: string; step?: string; args?: Record<string, string> };

const TEXTS: Record<string, string> = {
  "child-none": "choose which case type it opens",
  "child-missing": "the case type “{process}” does not exist or is not published",
  "time-none": "say how long to wait",
  "time-bad": "“{value}” is not a time: choose one from the list",
  "cond-bad": "the condition cannot be worked out: choose it again",
  "cond-unknown": "the condition asks about “{field}”, which is neither in the case data nor on a form",
  "cond-open": "a condition is not finished: say what it is compared with",
  "rule-open": "the validation rule “{rule}” does not say yet what must be true",
  "rule-bad": "the validation rule “{rule}” cannot be worked out: choose its condition again",
  "form-open": "form “{form}”: the condition at “{field}” is not finished",
  "form-circle": "form “{form}”: these are worked out from each other, so none of them has a value: {fields}",
  "form-sample": "form “{form}”: “{field}” still has the words it started with ({words})",
  "form-shared": "“{field}” of the form “{form}” and “{field2}” of the form “{form2}” are kept in the same place: the later answer replaces the earlier one",
  "key-types": "“{field}” of the form “{form}” and “{field2}” of the form “{form2}” are kept in the same place but hold different kinds of answers: give one of them another key",
  "key-word": "“{field}” of the form “{form}” has the key “{key}”, which is a word of conditions: give it another one",
  "letter-signer": "the letter “{letter}” cannot be signed by itself: {people} people have the role “{role}”, and it needs exactly one, unless whoever finishes the step has it",
  offer: "the kind of request “{offer}”: {why}",
  "decision-none": "choose the rule table",
  "connector-none": "choose the integration",
  "host-no": "this server may not call the address “{address}”: ask whoever looks after the server",
  "message-none": "write the name of the message",
  nobody: "say who does it",
  "role-empty": "nobody has the role “{role}” yet",
  "each-not-list": "“{field}” is not a table or a list: choose another",
  "no-otherwise": "say where the case goes when no condition fits",
  "start-event": "nothing opens a case from this start by itself: a person or another system opens it",
  "start-clock": "cases are opened at this start once a rule for it is switched on",
  "extra-form-none": "the form of the task “{task}” does not exist",
  "extra-form-kind": "the form of the task “{task}” asks for consent, a signature or points, which only a step can",
  "extra-nobody": "tasks may be added, but none is offered",
  "reopen-off": "a closed case would go on from this step, which is switched off",
  "event-sub": "a part that starts by an event is not run yet: take it out",
  "each-early": "the condition to stop before every one is done is not followed: everyone is waited for",
  panel: "{why}",
  flow: "{why}",
};
// reasons the server writes with a number or an id inside
const WHY: [RegExp, string][] = [
  [/^level (\d+) has nobody responsible$/, "level {1} has nobody responsible"],
  [/^level (\d+) has no limit/, "level {1} has no limit, so the levels after it are never used"],
  [/^the limit of level (\d+) must be higher/, "the limit of level {1} must be higher than the one before"],
  [/^the amount field "([^"]*)" is not in the case data$/, "the amount “{1}” is not in the case data"],
  [/^"([^"]*)" of form "([^"]*)" has the key "([^"]*)", which a step done in rounds needs itself$/, "“{1}” of the form “{2}” has the key “{3}”, which a step done in rounds needs itself: give it another one"],
  [/^the rounds are counted from .([^"]*)., which is not a date of the case$/, "the rounds are counted from “{1}”, which is not a date of the case: choose another date"],
  [/^the head of the page names a field "([^"]*)" that no form asks$/, "the head of the page names “{1}”, which no form asks: choose another field"],
  [/^the task "([^"]*)": "([^"]*)" is not a step somebody does$/, "the task “{1}”: “{2}” is not a step somebody does"],
  [/^the task "([^"]*)": the step "([^"]*)" cannot wait for a task$/, "the task “{1}”: the step “{2}” cannot wait for a task"],
  [/^the task "([^"]*)": there is no stage "([^"]*)"$/, "the task “{1}”: there is no stage “{2}”"],
  [/^the case cannot go on from ["]([^"]*)["]: choose a step/, "a closed case cannot go on from “{1}”: choose a step one person or a group does, and not one beside others"],
  [/^two (?:lines|steps) have the id "([^"]*)"/, "“{1}” is there twice, and only the last one counts: give one of them another id"],
  [/^the loop drawn at the step is not run/, "the loop drawn at the step is not run: draw a line back to it instead"],
  [/^it is attached to "([^"]*)", which is no step/, "it hangs on “{1}”, which is no step of the flow: it would never come"],
  [/has no outgoing flow$/, "nothing comes after it"],
  [/has no start event$/, "the flow has no start"],
  [/references unknown node$/, "a line leads nowhere"],
];

/** The reason of the server in the language of the screen. */
export function whyText(why = ""): string {
  const s = why.replace(/^(?:invalid request|bpmn|engine): /, "");
  for (const [re, text] of WHY) { const m = re.exec(s); if (m) return t(text).replace(/\{(\d)\}/g, (_, i) => m[Number(i)] ?? ""); }
  return listError(s);
}

export function problemText(p: Problem): string {
  const said = TEXTS[p.code] ? t(TEXTS[p.code]).replace(/\{(\w+)\}/g, (_, k) => (k === "why" ? whyText(p.args?.why) : p.args?.[k] ?? "")) : p.args?.why ? whyText(p.args.why) : p.code;
  return p.step ? `${p.step}: ${said}` : said.charAt(0).toUpperCase() + said.slice(1);
}

/** The id a step of the stages gets in the flow. */
export const nodeId = (key: string) => key.replace(/-/g, "_");

/** The step of the stages a part of the generated flow belongs to: its own choice, condition or join. */
export function stepOf(node: string, keys: string[]): string | undefined {
  const own = (n: string) => keys.find((k) => nodeId(k) === n);
  return own(node) ?? own(node.replace(/_(when|ok|join|split|sync)$/, ""));
}

/** The problems a refused request came with. */
export const problemsOf = (e: unknown): Problem[] => {
  const x = (e as { body?: { problems?: Problem[] | null } } | undefined)?.body?.problems;
  return Array.isArray(x) ? x : [];
};
