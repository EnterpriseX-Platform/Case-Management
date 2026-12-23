"use client";
// The forms of a case on paper: all of them, or one.
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import FormSheet from "@lowcode/forms/FormSheet";
import { Empty, Err, Page } from "@/components/ui";
import { api, GroupState, Schema } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { ScoreResult } from "@/components/Scores";
import { useLoad } from "@lowcode/core/useLoad";

type Print = { number: string; title: string; forms: { key: string; name: string; schema: Schema; sentAt?: string; sentBy?: string; step?: string; own?: Record<string, unknown> | null }[]; vars: Record<string, any>; scores?: GroupState[] | null };

export default function CaseOnPaper() {
  const { id } = useParams<{ id: string }>();
  const { data: x, error } = useLoad(() => api.get<Print>(`/api/cases/${id}/print`), [id]);
  const [one, setOne] = useState("");
  const forms = (x?.forms ?? []).filter((f) => !one || f.key === one);
  // the same form may have been sent by several steps that decide: then the step tells them apart
  const nameOf = (f: Print["forms"][number]) => (f.step && f.step !== f.name && (x?.forms.filter((y) => y.name === f.name).length ?? 0) > 1 ? `${f.name} - ${f.step}` : f.name);
  return <Page title={x ? `${x.number} ${x.title}`.trim() : t("Case")} crumb={{ href: `/cases/${id}`, label: t("Case") }} actions={forms.length > 0 && <>
    {(x?.forms.length ?? 0) > 1 && <span className="fp-pick"><Dropdown options={[{ value: "", label: t("All forms of the case") }, ...x!.forms.map((f) => ({ value: f.key, label: nameOf(f) }))]} value={one} onChange={(v) => setOne(v ?? "")} /></span>}
    <button className="btn" onClick={() => window.print()}>{t("Print or save as PDF")}</button></>}>
    <Err e={error} />{x && !x.forms.length && <Empty>{t("This case has no forms yet.")}</Empty>}
    {forms.map((f) => <FormSheet key={f.key} form={{ name: nameOf(f), schema: { ...f.schema, fields: f.schema.fields ?? [] } }} data={{ ...x!.vars, ...(f.own ?? {}) }} draft={!f.sentAt} number={x!.number} title={x!.title} sent={f.sentAt ? { at: f.sentAt, by: f.sentBy } : undefined} />)}
    {!one && x?.scores?.map((g, i) => g.score && <article key={i} className="lt-sheet fp"><h2>{g.step}</h2><p className="small">{x.number} {x.title}</p><ScoreResult s={g.score} /></article>)}
  </Page>;
}
