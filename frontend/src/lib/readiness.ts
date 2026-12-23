// Readiness checks of an app version, shared by the Stages checklist and the
// submit / approve / publish confirmation. Role and form count whether they
// were set on Stages or on Screens & routing.
import type { Lifecycle, LCStep, Panel, Step } from "./api";
import { t } from "./i18n.ts";
import { nodeId } from "@lowcode/core/problems";

/** code: what the server calls the same thing; steps: those to put right, by their id in the flow; fix: what to do there. */
export type Check = { ok: boolean; text: string; code?: string; fix?: string; steps?: { node: string; name: string }[] };

/** Codes of the server that say the same as a check here. */
export const CHECKED = ["nobody", "connector-none", "decision-none"];

/** Whether a group step knows whom to ask. */
export const groupKnown = (p?: Panel | null) => !!p && (p.kind === "levels" ? !!p.levels?.length && p.levels.every((l) => !!l.role) : !!(p.role || p.field));

export function readiness(l: Lifecycle | undefined, routed: Step[] | undefined): Check[] {
  const stages = l?.stages ?? [];
  const allSteps = stages.flatMap((x) => x.steps ?? []);
  const human = allSteps.filter((x) => x.kind === "task" || x.kind === "approval");
  const bind = (x: LCStep) => (routed ?? []).find((r) => r.nodeId === nodeId(x.key))?.binding;
  const hasRole = (x: LCStep) => {
    if (x.group) return groupKnown(x.group);
    if (x.doer) return true; // who opened the case
    const b = bind(x), r = b?.route;
    return !!(x.role || b?.role || r?.queue || r?.user || r?.expr || r?.related);
  };
  const hasForm = (x: LCStep) => { const b = bind(x); return !!(x.form || x.screen || x.url || b?.formKey || b?.url || b?.ui === "none"); };
  const check = (bad: LCStep[], wrong: string, fix: string, right: string, code?: string): Check => (bad.length ? { ok: false, code, text: t(wrong), fix: t(fix), steps: bad.map((x) => ({ node: nodeId(x.key), name: x.name })) } : { ok: true, text: t(right) });
  return [
    { ok: stages.some((x) => x.kind === "primary" && (x.steps ?? []).length > 0), text: t("The case has at least one stage with steps") },
    check(human.filter((x) => !hasRole(x)), "Steps without someone responsible", "say who does it", "Every step has someone responsible", "nobody"),
    check(human.filter((x) => !hasForm(x)), "Steps without a form", "choose a form", "Every task has a form"),
    check(allSteps.filter((x) => x.kind === "automation" && !x.connector), "Automations without an integration", "choose the integration", "Every automation calls an integration", "connector-none"),
    check(allSteps.filter((x) => x.kind === "decision" && !x.decision), "Decisions without a rule table", "choose the rule table", "Every decision uses a rule table", "decision-none"),
  ];
}

/** Where a problem that is not at a step is put right: at a rule of the data, or on a form. */
export function problemPage(p: { code?: string; args?: Record<string, string> }, studio: string): string | undefined {
  const a = p.args ?? {}, form = a.formKey || (a.formName ? a.form : "");
  return form ? `/designer/forms/${encodeURIComponent(form)}` : a.place === "rule" || a.rule || p.code?.startsWith("rule-") ? `${studio}/data` : undefined;
}
