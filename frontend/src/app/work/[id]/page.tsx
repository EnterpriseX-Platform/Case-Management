"use client";
import { t } from "@/lib/i18n";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, Audit, Case, DataFieldDef, Form, Screen, Version, Work, workChanged } from "@/lib/api";
import CaseData from "@/components/CaseData";
import { doneText } from "@/components/InlineTask";
import { useLoad } from "@/lib/useLoad";
import { useSession } from "@/lib/useSession";
import FormRenderer, { validate } from "@/components/FormRenderer";
import ScreenRenderer from "@/components/ScreenRenderer";
import { Err, Page, Status } from "@/components/ui";

type WorkView = { work: Work; form?: Form; screen?: Screen; vars?: Record<string, any>; callback?: string; fields?: DataFieldDef[] | null };
type CaseView = { case: Case; audit: Audit[]; version: Version; children: Case[]; people?: Record<string, string> | null };

export default function TaskPage() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter();
  const s = useSession();
  const { data, error, reload } = useLoad(() => api.get<WorkView>(`/api/work/${id}`), [id]);
  const [cv, setCv] = useState<CaseView>();
  const [d, setD] = useState<Record<string, any>>({});
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!data) return;
    api.get<CaseView>(`/api/cases/${data.work.caseId}`).then(setCv).catch(() => {});
    // prefill with current case values for fields of this form
    const pre: Record<string, any> = { ...(data.work.input ?? {}) };
    if (!("loopCounter" in pre)) for (const f of data.form?.schema.fields ?? []) if (data.vars && f.key in data.vars && !(f.key in pre)) pre[f.key] = data.vars[f.key];
    setD(pre);
  }, [data]);

  if (!data) return <Page title="Task"><Err e={error} /></Page>;
  const w = data.work;
  const done = w.status === "done" || w.status === "cancelled";
  const mine = w.assignee === s?.id;
  const fields = data.form?.schema.fields ?? [];
  // case data shows beside the form (caseInfo widget) or, on screens without it, above the form
  const hasInfo = !data.screen || data.screen.layout.rows.some((row) => row.cols.some((c) => c.widget === "caseInfo"));

  const submit = async (approve?: boolean) => {
    const v = validate(fields, d, data.form?.schema.pages);
    setErrs(v);
    if (Object.keys(v).length) return;
    setBusy(true);
    try {
      if (!mine) await api.post(`/api/work/${w.id}/claim`);
      const out = { ...d };
      for (const f of fields) if (f.type === "display" || f.type === "section") delete out[f.key];
      if (w.decision && approve !== undefined) out[w.decision] = approve;
      await api.post(`/api/work/${w.id}/complete`, out);
      workChanged();
      try { sessionStorage.setItem("cm.flash", `${w.caseNumber} · ${doneText(w, w.decision ? approve : undefined)}`); } catch { /* storage blocked */ }
      r.push("/work");
    } catch (x: any) {
      setE(x.message);
    } finally {
      setBusy(false);
    }
  };

  let body: React.ReactNode;
  if (w.ui === "external") {
    const src = w.url ? `${w.url}${w.url.includes("?") ? "&" : "?"}callback=${encodeURIComponent(data.callback ?? "")}&case=${w.caseNumber}` : "";
    body = (
      <div>
        <h3>{w.name}</h3>
        {w.embed ? <iframe className="ext" src={src} />
          : <a className="btn" href={src} target="_blank" rel="noreferrer">{t("Open external screen")}</a>}
        <div className="muted small">{t("This step completes when the external system calls back")}</div>
        {!done && <div className="bar"><button className="btn-s" onClick={reload}>{t("Refresh status")}</button></div>}
      </div>
    );
  } else {
    body = (
      <div>
        <h3>{w.name}</h3>
        {!hasInfo && <CaseData fields={data.fields} vars={data.vars} skip={fields.map((f) => f.key)} />}
        {data.form ? <FormRenderer fields={fields} pages={data.form.schema.pages} data={d} onChange={setD} readOnly={done} errors={errs} />
          : <div className="muted">{t("This step has no form")}</div>}
        <Err e={e} />
        {!done && (
          <div className="bar">
            {w.decision ? <><button className="btn" disabled={busy} onClick={() => submit(true)}>{t("Approve")}</button><button className="btn-o danger" disabled={busy} onClick={() => submit(false)}>{t("Reject")}</button></>
              : <button className="btn" disabled={busy} onClick={() => submit()}>{t(w.ui === "none" ? "Mark as done" : "Submit")}</button>}
            {!mine && !w.assignee && <button className="btn-o" onClick={() => api.post(`/api/work/${w.id}/claim`).then(() => { reload(); workChanged(); }).catch((x) => setE(x.message))}>{t("Claim")}</button>}
          </div>
        )}
      </div>
    );
  }

  return (
    <Page title={`${w.caseNumber} · ${w.name}`} actions={<Status s={w.status} />}>
      <ScreenRenderer screen={data.screen ?? undefined}
        ctx={{ form: body, c: cv?.case, version: cv?.version, audit: cv?.audit ?? [], children: cv?.children ?? [], vars: data.vars, fields: data.fields, people: cv?.people ?? {} }} />
    </Page>
  );
}
