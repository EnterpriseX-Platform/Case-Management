// What keeps a version from running, in words, and where it is put right. The
// server finds it (GET /api/versions/{id}/problems, or a refused submit) and
// names it by a code; the step is the id it has in the flow.
import { t } from "./i18n.ts";

export type Problem = { level: "error" | "warning"; code: string; node?: string; step?: string; args?: Record<string, string> };

const TEXTS: Record<string, string> = {
  "child-none": "choose which case type it opens",
  "child-missing": "the case type “{process}” does not exist or is not published",
  "time-none": "say how long to wait",
  "time-bad": "“{value}” is not a time: choose one from the list",
  "cond-bad": "the condition cannot be worked out: choose it again",
  "cond-unknown": "the condition asks about “{field}”, which is neither in the case data nor on a form",
  "decision-none": "choose the rule table",
  "connector-none": "choose the integration",
  "message-none": "write the name of the message",
  nobody: "say who does it",
  "role-empty": "nobody has the role “{role}” yet",
  "each-not-list": "“{field}” is not a table or a list: choose another",
  "no-otherwise": "say where the case goes when no condition fits",
  panel: "{why}",
  flow: "{why}",
};
// reasons the server writes with a number or an id inside
const WHY: [RegExp, string][] = [
  [/^level (\d+) has nobody responsible$/, "level {1} has nobody responsible"],
  [/^level (\d+) has no limit/, "level {1} has no limit, so the levels after it are never used"],
  [/^the limit of level (\d+) must be higher/, "the limit of level {1} must be higher than the one before"],
  [/^the amount field "([^"]*)" is not in the case data$/, "the amount “{1}” is not in the case data"],
  [/has no outgoing flow$/, "nothing comes after it"],
  [/has no start event$/, "the flow has no start"],
  [/references unknown node$/, "a line leads nowhere"],
];

/** The reason of the server in the language of the screen. */
export function whyText(why = ""): string {
  const s = why.replace(/^(?:invalid request|bpmn|engine): /, "");
  for (const [re, text] of WHY) { const m = re.exec(s); if (m) return t(text).replace(/\{(\d)\}/g, (_, i) => m[Number(i)] ?? ""); }
  return t(s);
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
