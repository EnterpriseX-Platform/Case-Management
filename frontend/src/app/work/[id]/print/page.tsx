"use client";
// The form of a piece of work on paper, as far as it is filled in.
import FormSheet from "@lowcode/forms/FormSheet";
import { Err, Page } from "@/components/ui";
import { api, Form, Work } from "@/lib/api";
import { computeForm, startValues } from "@lowcode/forms/formcalc";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";

/** On paper nobody signs under the words of who decided before. */
const blank = (others: string[] = [], draft?: Record<string, unknown>) => Object.fromEntries(others.filter((k) => !draft || !(k in draft)).map((k) => [k, undefined]));

export default function WorkOnPaper() {
  const { id } = useParams<{ id: string }>();
  const { data: x, error } = useLoad(() => api.get<{ work: Work; form?: Form; vars?: Record<string, any>; others?: string[]; own?: Record<string, unknown>; can?: { print?: boolean } }>(`/api/work/${id}`), [id]);
  const no = x?.can?.print === false, f = no ? undefined : x?.form, w = x?.work, done = w?.status === "done";
  const data = f && w ? { ...x!.vars, ...computeForm(f.schema.fields ?? [], done ? { ...x!.vars } : startValues(w, f.schema.fields, x!.vars, x!.others), x!.vars), ...(done ? x!.own : blank(x!.others, w.draft)) } : {};
  return <Page title={w?.name ?? t("Work")} crumb={{ href: `/work/${id}`, label: t("Back to the form") }} actions={f && <button className="btn" onClick={() => window.print()}>{t("Print or save as PDF")}</button>}>
    <Err e={error} />{no && <p className="muted">{t("Your role may not print this.")}</p>}{x && !no && !f && <p className="muted">{t("This step has no form")}</p>}
    {f && w && <FormSheet form={f} data={data} draft={!done} number={w.caseNumber} title={w.caseTitle} sent={done && w.completedAt ? { at: w.completedAt } : undefined} />}
  </Page>;
}
