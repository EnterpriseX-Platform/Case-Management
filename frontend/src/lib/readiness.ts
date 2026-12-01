// Readiness checks of an app version, shared by the Stages checklist and the
// submit / approve / publish confirmation. Role and form count whether they
// were set on Stages or on Screens & routing.
import { Lifecycle, LCStep, Step } from "./api";
import { t } from "./i18n";

export type Check = { ok: boolean; text: string };

export function readiness(l: Lifecycle | undefined, routed: Step[] | undefined): Check[] {
  const stages = l?.stages ?? [];
  const allSteps = stages.flatMap((x) => x.steps ?? []);
  const human = allSteps.filter((x) => x.kind === "task" || x.kind === "approval");
  const bind = (x: LCStep) => (routed ?? []).find((r) => r.nodeId === x.key.replace(/-/g, "_"))?.binding;
  const hasRole = (x: LCStep) => { const b = bind(x); return !!(x.role || b?.role || b?.route?.queue || b?.route?.user || b?.route?.expr); };
  const hasForm = (x: LCStep) => { const b = bind(x); return !!(x.form || x.screen || x.url || b?.formKey || b?.url || b?.ui === "none"); };
  const noRole = human.filter((x) => !hasRole(x)).map((x) => x.name);
  const noForm = human.filter((x) => !hasForm(x)).map((x) => x.name);
  return [
    { ok: stages.some((x) => x.kind === "primary" && (x.steps ?? []).length > 0), text: t("The case has at least one stage with steps") },
    { ok: !noRole.length, text: noRole.length ? `${t("Steps without someone responsible")}: ${noRole.join(", ")}` : t("Every step has someone responsible") },
    { ok: !noForm.length, text: noForm.length ? `${t("Steps without a form")}: ${noForm.join(", ")}` : t("Every task has a form") },
    { ok: allSteps.filter((x) => x.kind === "automation").every((x) => !!x.connector), text: t("Every automation calls an integration") },
    { ok: allSteps.filter((x) => x.kind === "decision").every((x) => !!x.decision), text: t("Every decision uses a rule table") },
  ];
}
