"use client";
// Case view: stage bar, summary, actions, and tabs for work, data, related
// cases, timeline and flow. Supervisors can move steps and cancel.
import { roleText } from "@/lib/app";
import Link from "@/components/TLink";
import { useOrgNames } from "@/lib/orgs";
import { useParams } from "@/lib/nav";
import { useEffect, useState } from "react";
import { changes } from "@/lib/audit";
import { api, ActionView, Audit, Case, CaseModel, DataFieldDef, EventRec, Form, Screen, StageView, Version, Work } from "@/lib/api";
import { dt, fieldValue, loopLabel, money, overdue } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useDialog } from "@/components/useDialog";
import { useLoad } from "@/lib/useLoad";
import { has, useSession } from "@/lib/useSession";
import Dropdown from "@/components/Dropdown";
import FormRenderer, { validate } from "@/components/FormRenderer";
import Modal from "@/components/Modal";
import StageBar from "@/components/StageBar";
import { Viewer } from "@/components/Bpmn";
import ScreenRenderer, { auditComment, auditText } from "@/components/ScreenRenderer";
import CaseData from "@/components/CaseData";
import CaseLetters from "@/components/CaseLetters";
import { CaseFiles } from "@/components/Files";
import { Err, Page, Status } from "@/components/ui";

type Incident = { id: string; nodeName: string; message: string; status: string };
type CaseView = {
  case: Case; work: Work[]; audit: Audit[]; version: Version & { model?: CaseModel }; children: Case[]; incidents?: Incident[];
  stages?: StageView[]; actions?: ActionView[]; mine?: string[]; missing?: string[]; related?: Case[]; parent?: Case; events?: EventRec[];
  fields?: DataFieldDef[] | null; people?: Record<string, string> | null;
  /** sent in on the web */ public?: { at: string; from: string; due?: string } | null;
};
const TABS = ["page", "work", "data", "files", "related", "timeline", "flow"] as const;
type Tab = (typeof TABS)[number];

const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);
const fmt = (v: unknown, f?: Parameters<typeof fieldValue>[1] | string) => fieldValue(v, typeof f === "string" ? { type: f } : f);

export default function CasePage() {
  useOrgNames();
  const { id } = useParams<{ id: string }>();
  const s = useSession();
  // Go encodes empty slices as null: normalise once here
  const { data, error, reload } = useLoad(() => api.get<CaseView>(`/api/cases/${id}`).then((d) => ({
    ...d, work: d.work ?? [], audit: d.audit ?? [], children: d.children ?? [], incidents: d.incidents ?? [],
    stages: d.stages ?? [], actions: d.actions ?? [], missing: d.missing ?? [], related: d.related ?? [], events: d.events ?? [],
    case: { ...d.case, instance: { ...d.case.instance, tokens: d.case.instance.tokens ?? [], history: d.case.instance.history ?? [] } },
  })), [id]);
  // the page made for cases of this type, shown first
  const { data: page } = useLoad(() => api.get<Screen | null>(`/api/cases/${id}/page`).catch(() => null), [id]);
  // the open tab stands in the address, so going back or a link opens it again
  const [picked, setPicked] = useState<Tab>();
  useEffect(() => setPicked(TABS.find((x) => x === new URLSearchParams(location.search).get("tab"))), [id]);
  const setTab = (x: Tab) => { setPicked(x); history.replaceState(history.state, "", `${location.pathname}?tab=${x}`); };
  const tab: Tab = picked ?? (page ? "page" : "timeline");
  const dlg = useDialog();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [moveTok, setMoveTok] = useState("");
  const [moveTo, setMoveTo] = useState("");
  const [reason, setReason] = useState("");
  const [action, setAction] = useState<ActionView>();
  const [aform, setAform] = useState<Form>();
  const [adata, setAdata] = useState<Record<string, any>>({});
  const [aerr, setAerr] = useState<Record<string, string>>({});
  const [relate, setRelate] = useState("");
  useEffect(() => {
    setAform(undefined); setAdata({}); setAerr({});
    if (action?.formKey) api.get<Form>(`/api/forms/${action.formKey}`).then(setAform).catch(() => {});
  }, [action]);

  if (!data) return <Page title={t("Case")}><Err e={error} /></Page>;
  const c = data.case;
  const model = data.version.model;
  const sup = has(s, "cm:supervisor");
  const running = c.status === "running";
  const nodes = Array.from(data.version.bpmn.matchAll(/<(userTask|manualTask|task)\s[^>]*id="([^"]+)"[^>]*name="([^"]*)"/g)).map((m) => ({ value: m[2], label: m[3] || m[2] }));
  const act = (p: Promise<unknown>, ok?: string) => p.then(() => { reload(); setE(undefined); if (ok) setMsg(ok); }).catch((x) => setE(x.message));
  const open = data.work.filter((w) => w.status === "open" || w.status === "claimed");
  // what the viewer can do right here: assigned to them, or open in one of their queues
  const mineNow = open.filter((w) => (data.mine ?? []).includes(w.id));
  const stageName = (k?: string) => model?.stages?.find((x) => x.key === k)?.name ?? k;
  const summary = (model?.data ?? []).filter((f) => f.summary);
  const who = (u?: string) => (u ? data.people?.[u] ?? u : "");

  const runAction = async () => {
    if (!action) return;
    const fields = aform?.schema.fields ?? [];
    const v = validate(fields, adata, aform?.schema.pages);
    setAerr(v);
    if (Object.keys(v).length) return;
    try {
      const r = await api.post<Case>(`/api/cases/${c.id}/actions/${action.key}`, adata);
      setAction(undefined);
      setMsg(action.kind === "child" ? `${t("Child case opened")}: ${r.number}` : `${action.label}: ${t("done")}`);
      setE(undefined);
      reload();
    } catch (x: any) { setAerr({ _: x.message }); }
  };

  // timeline: stage changes + audit entries, newest first
  const timeline = [
    ...(data.events ?? []).filter((x) => x.type === "stage").map((x) => ({ at: x.at, by: x.by ?? "", text: `${t("Entered stage")} ${stageName(x.node)}`, stage: true })),
    ...data.audit.filter((a) => a.action !== "case.view").map((a) => ({ at: a.at, by: a.actor, text: auditText(a, data.version.bpmn), note: auditComment(a, data.fields), stage: false, ch: changes(a.data).filter((x) => x.was), erased: !!a.data?.erased })),
  ].sort((a, b) => b.at.localeCompare(a.at));

  return (
    <Page title={c.title ? `${c.number} · ${c.title}` : c.number} actions={<>
      <Status s={c.status} />
      {(data.actions ?? []).filter((a) => a.allowed).map((a) => (
        <button key={a.key} className="btn-o" onClick={() => setAction(a)}>{a.label}</button>
      ))}
    </>}>
      {dlg.node}
      <Err e={e ?? c.instance.error} />{msg && <div className="ok">{msg}</div>}
      {(data.incidents ?? []).filter((i) => i.status === "open").map((i) => (
        <div key={i.id} className="err">{t("Incident at")} {i.nodeName}: {i.message} · <Link href="/incidents">{t("Resolve")}</Link></div>
      ))}
      {(data.missing ?? []).length > 0 && running && <div className="warn">{t("Missing data")}: {data.missing!.join(", ")}</div>}

      {c.erased && <div className="warn">{t("The data of this case was destroyed on")} {dt(c.erased.at)}: {c.erased.reason}</div>}
      {c.hold && <div className="warn">{t("Legal hold: this case must not be destroyed.")} {c.hold.reason}</div>}

      {/* who has it, until when, and the way to one's own step; the work itself is done on its own page */}
      {running && open.length > 0 && (
        <div className={"now" + (mineNow.length ? " now-me" : "")}>
          {open.slice(0, 4).map((w) => {
            const me = mineNow.includes(w);
            return (
              <div key={w.id} className="now-row">
                <span><b>{w.name}</b>{loopLabel(w.input, w.assignee)}<span className="small muted"> {me ? t("your turn") : `${t("waiting for")} ${who(w.assignee) || (w.queue ? w.queue : roleText(w.role)) || "-"}`}</span></span>
                {w.dueAt && <span className={"small" + (overdue(w.dueAt) ? " late-t" : " muted")}>{t("Due")} {dt(w.dueAt)}</span>}
                {me && <Link className="btn" href={`/work/${w.id}`}>{t("Do this step")}</Link>}
              </div>
            );
          })}
          {open.length > 4 && <div className="small muted">{t("and")} {open.length - 4} {t("more")}</div>}
        </div>
      )}

      <StageBar stages={data.stages ?? []} />
      {data.public && <div className="cs-pub small"><b>{t("Sent in on the web")}</b><span>{t("Received")} {dt(data.public.at)}</span>{data.public.from !== data.public.at && <span>{t("Counts from")} {dt(data.public.from)}</span>}{data.public.due && <span className={running && overdue(data.public.due) ? "late-t" : ""}>{t("Answer by")} {dt(data.public.due)}</span>}</div>}
      <div className="case-head">
        {!(data.stages ?? []).length && c.stage && <div className="kv1"><span>{t("Stage")}</span><span>{stageName(c.stage)}</span></div>}
        {summary.filter((f) => filled(c.instance.vars[f.key])).map((f) => <div key={f.key} className="kv1"><span>{f.label}</span><span>{fmt(c.instance.vars[f.key], f)}</span></div>)}
        <div className="kv1"><span>{t("Initiator")}</span><span>{who(c.createdBy)}</span></div>
        <div className="kv1"><span>{t("Created")}</span><span>{dt(c.createdAt)}</span></div>
        {data.parent && <div className="kv1"><span>{t("Parent case")}</span><Link href={`/cases/${data.parent.id}`}>{data.parent.number}</Link></div>}
      </div>

      <div className="tabs">
        {([...(page ? [["page", t("Overview")]] : []), ["timeline", t("Timeline")], ["data", t("Data")], ["files", t("Files")], ["related", `${t("Related")} (${data.children.length + (data.related?.length ?? 0)})`],
          ["work", `${t("Open work")} (${open.length})`], ["flow", t("Flow diagram")]] as [Tab, string][]).map(([k, label]) => (
          <button key={k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{label}</button>
        ))}
      </div>

      {tab === "page" && page && <ScreenRenderer screen={page} ctx={{ c, version: data.version, audit: data.audit, children: data.children, vars: c.instance.vars, fields: data.fields, people: data.people ?? undefined }} />}

      {tab === "work" && (
        <section className="card">
          {open.length ? (
            <table className="tbl">
              <thead><tr><th>{t("Step")}</th><th>{t("Stage")}</th><th>{t("Role")}</th><th>{t("Assignee")}</th><th>{t("Due")}</th><th /></tr></thead>
              <tbody>
                {open.map((w) => (
                  <tr key={w.id} className={overdue(w.dueAt) ? "late" : ""}>
                    <td><Link href={`/work/${w.id}`}>{w.name}</Link>{loopLabel(w.input)}</td>
                    <td>{stageName(model?.stages?.find((x) => x.steps?.includes(w.node))?.key) ?? "-"}</td>
                    <td>{w.queue ? `${t("Queue")} ${w.queue}` : roleText(w.role)}</td><td>{who(w.assignee) || "-"}</td><td className="nw">{dt(w.dueAt)}</td>
                    <td className="nw">{sup && <button className="link" onClick={() => { setMoveTok(w.tokenId); setMoveTo(""); }}>{t("Move step")}</button>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : <div className="muted small">{t("No open work")}</div>}
          {sup && moveTok && (
            <div className="row3 mt">
              <Dropdown placeholder={t("Target step")} value={moveTo} onChange={setMoveTo} options={nodes} />
              <input placeholder={t("Reason")} value={reason} onChange={(x) => setReason(x.target.value)} />
              <div>
                <button className="btn" disabled={!moveTo} onClick={() => act(api.post(`/api/cases/${c.id}/move`, { token: moveTok, to: moveTo, reason })).then(() => setMoveTok(""))}>{t("Move")}</button>
                <button className="link" onClick={() => setMoveTok("")}>{t("Cancel")}</button>
              </div>
            </div>
          )}
          {sup && running && (
            <div className="bar"><button className="btn-o danger" onClick={async () => {
              const why = await dlg.prompt(t("Cancel case"), t("Reason for cancelling"), "", { ok: t("Cancel case"), danger: true });
              if (why) act(api.post(`/api/cases/${c.id}/cancel`, { reason: why }));
            }}>{t("Cancel case")}</button></div>
          )}
        </section>
      )}

      {tab === "data" && (
        <section className="card">
          <CaseData all fields={data.fields ?? model?.data} vars={c.instance.vars} />
          {!(data.fields ?? model?.data ?? []).length && <div className="muted small">{t("No case data")}</div>}
        </section>
      )}

      {tab === "files" && <><CaseLetters caseId={c.id} /><CaseFiles caseId={c.id} canUpload={!c.erased} /></>}

      {tab === "related" && (
        <section className="card">
          <h3>{t("Sub-cases")}</h3>
          {data.children.length ? (
            <table className="tbl"><thead><tr><th>{t("No.")}</th><th>{t("Title")}</th><th>{t("Stage")}</th><th>{t("Status")}</th></tr></thead>
              <tbody>{data.children.map((k) => <tr key={k.id}><td><Link href={`/cases/${k.id}`}>{k.number}</Link></td><td>{k.title}</td><td>{k.stage ?? "-"}</td><td><Status s={k.status} /></td></tr>)}</tbody></table>
          ) : <div className="muted">-</div>}
          <h3 className="mt">{t("Related cases")}</h3>
          {data.related?.length ? (
            <table className="tbl"><tbody>{data.related.map((k) => (
              <tr key={k.id}><td><Link href={`/cases/${k.id}`}>{k.number}</Link></td><td>{k.title}</td><td><Status s={k.status} /></td>
                <td className="r"><button className="link danger" onClick={() => act(api.post(`/api/cases/${c.id}/related`, { other: k.id, link: false }))}>{t("Unlink")}</button></td></tr>
            ))}</tbody></table>
          ) : <div className="muted">-</div>}
          <div className="row3 mt">
            <input placeholder={t("Case no.")} value={relate} onChange={(x) => setRelate(x.target.value)} />
            <div><button className="btn-s" disabled={!relate} onClick={() => act(api.post(`/api/cases/${c.id}/related`, { other: relate.trim(), link: true })).then(() => setRelate(""))}>{t("Link case")}</button></div>
          </div>
        </section>
      )}

      {tab === "timeline" && (
        <section className="card">
          <ol className="timeline">
            {timeline.map((x, i) => (
              <li key={i}><span className="small muted">{dt(x.at)}<br />{who(x.by)}</span><span className={x.stage ? "tl-stage" : ""}>{x.text}{"note" in x && x.note ? <div className="small muted">{String(x.note)}</div> : null}
                {("ch" in x ? (x.ch as ReturnType<typeof changes>) : []).map((y) => <div key={y.key} className="small tl-ch">{(data.fields ?? []).find((f) => f.key === y.key)?.label ?? y.key}: <s>{fmt(y.from, (data.fields ?? []).find((f) => f.key === y.key))}</s> → {fmt(y.to, (data.fields ?? []).find((f) => f.key === y.key))}</div>)}
                {"erased" in x && !!x.erased && <div className="small muted">{t("The personal values of this entry were destroyed.")}</div>}</span></li>
            ))}
          </ol>
          {has(s, "cm:admin") && !c.erased && <div className="bar mt"><button className="btn-s" onClick={async () => {
            const why = await dlg.prompt(t(c.hold ? "End the legal hold" : "Put on legal hold"), t("Reason"));
            if (why) act(api.put(`/api/cases/${c.id}/hold`, { on: !c.hold, reason: why }));
          }}>{t(c.hold ? "End the legal hold" : "Put on legal hold")}</button></div>}
        </section>
      )}

      {tab === "flow" && (
        <section className="card">
          <Viewer xml={data.version.bpmn} active={(c.instance.tokens ?? []).map((x) => x.node)}
            done={Array.from(new Set(c.instance.history.filter((h) => h.event === "leave" || h.event === "enter").map((h) => h.node)))} />
        </section>
      )}

      {action && (
        <Modal title={action.label} onClose={() => setAction(undefined)} footer={<>
          <button className="btn-o" style={{ border: 0, background: "var(--cds-button-secondary)", color: "#fff" }} onClick={() => setAction(undefined)}>{t("Cancel")}</button>
          <button className={action.kind === "stage" ? "btn danger-fill" : "btn"} onClick={runAction}>{action.label}</button>
        </>}>
          {action.kind === "stage" && <p>{t("The case moves to stage")} <b>{stageName(action.target)}</b>. {t("Open work in the current stage is cancelled.")}</p>}
          {action.kind === "child" && <p>{t("A new case is opened and linked to this one.")}</p>}
          {aform && <FormRenderer fields={aform.schema.fields} pages={aform.schema.pages} data={adata} onChange={setAdata} errors={aerr} />}
          {aerr._ && <div className="err">{aerr._}</div>}
        </Modal>
      )}
    </Page>
  );
}
