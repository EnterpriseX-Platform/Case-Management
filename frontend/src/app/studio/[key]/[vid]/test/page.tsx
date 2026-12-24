"use client";
// Test run: start a sandbox case of this version (drafts too), act as any
// role, step through the flow and its sub-cases with the same form people get,
// and watch stage and data change.
// Test cases never appear in real work lists or reports.
import { stageLabel } from "@lowcode/core/tones";
import { useParams } from "@/lib/nav";
import { useCallback, useEffect, useRef, useState } from "react";
import { api, BackStep, Case, DataFieldDef, Form, GroupState, Lifecycle, StageView, Step, Version, Work } from "@/lib/api";
import type { Point } from "@lowcode/forms/differences";
import { dt, th } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";
import CaseData from "@/components/CaseData";
import FormRenderer, { validate } from "@lowcode/forms/FormRenderer";
import StageBar from "@/components/StageBar";
import TaskForm from "@/components/TaskForm";
import { Viewer } from "@lowcode/flow/Bpmn";
import { Err, Field, Status } from "@/components/ui";
import { roleText } from "@/lib/app";

type View = {
  case: Case; work: Work[] | null; children?: Case[] | null; fields?: DataFieldDef[] | null; people?: Record<string, string> | null;
  stages?: StageView[] | null; incidents?: { message: string; status: string; nodeName: string }[] | null;
};
type Opened = { work: Work; form?: Form; vars?: Record<string, unknown>; sendBack?: BackStep[] | null; group?: GroupState | null; reasons?: string[]; points?: Point[]; corrected?: Point[]; others?: string[] };

const isOpen = (w: Work) => w.status === "open" || w.status === "claimed";
const LAPS = 3; // sub-cases of sub-cases, but never without end

export default function TestRun() {
  const { key, vid } = useParams<{ key: string; vid: string }>();
  const { data: v } = useLoad(() => api.get<Version>(`/api/versions/${vid}`), [vid]);
  const { data: runs, reload: reloadRuns } = useLoad(() => api.get<Case[]>(`/api/cases?process=${key}&version=${vid}&test=1`), [key, vid]);
  const [caseId, setCaseId] = useState<string>();
  const [view, setView] = useState<View>();
  const [subs, setSubs] = useState<View[]>([]); // the sub-cases of the test case, and theirs
  const [at, setAt] = useState<string>(); // the work being done
  const [doing, setDoing] = useState<Opened>();
  const [msg, setMsg] = useState<string>();
  const me = useSession();
  const [vars, setVars] = useState("{}");
  const [startData, setStartData] = useState<Record<string, any>>({});
  const [startErrs, setStartErrs] = useState<Record<string, string>>();
  const [asJson, setAsJson] = useState(false);
  // the start form is the form of the first step people fill in
  const { data: startForm } = useLoad(async () => {
    const [l, steps] = await Promise.all([
      api.get<Lifecycle>(`/api/versions/${vid}/lifecycle`).catch(() => undefined),
      api.get<Step[]>(`/api/versions/${vid}/steps`).catch(() => [] as Step[]),
    ]);
    const first = (l?.stages ?? []).filter((x) => x.kind === "primary").flatMap((x) => x.steps ?? []).find((x) => x.kind === "task" || x.kind === "approval");
    const node = first?.key.replace(/-/g, "_");
    const key = first?.form || (steps ?? []).find((x) => x.nodeId === node)?.binding.formKey || (steps ?? []).find((x) => x.human && x.binding.formKey)?.binding.formKey;
    return key ? await api.get<Form>(`/api/forms/${key}`).catch(() => null) : null;
  }, [vid]);
  const [e, setE] = useState<string>();

  const shown = useRef<string | undefined>(undefined); // an answer that comes late must not bring back another test case
  shown.current = caseId;
  const load = useCallback(async (id = caseId) => {
    if (!id) return;
    const d = await api.get<View>(`/api/cases/${id}`);
    const below: View[] = [];
    let next = d.children ?? [];
    for (let i = 0; i < LAPS && next.length; i++) {
      const got = (await Promise.all(next.map((c) => api.get<View>(`/api/cases/${c.id}`).catch(() => undefined)))).filter((x) => !!x);
      below.push(...got);
      next = got.flatMap((x) => x.children ?? []);
    }
    if (shown.current === id) { setView(d); setSubs(below); }
  }, [caseId]);
  useEffect(() => { setAt(undefined); setMsg(undefined); load().catch((x) => setE(x.message)); }, [load]);

  const c = view?.case;
  const all = view ? [view, ...subs] : [];
  const open = all.flatMap((x) => (x.work ?? []).filter(isOpen).map((w) => ({ w, x })));
  const cur = (open.find(({ w }) => w.id === at) ?? open[0])?.w.id;
  useEffect(() => {
    setDoing(undefined);
    if (!cur) return;
    let old = false;
    api.get<Opened>(`/api/work/${cur}`).then((x) => { if (!old) setDoing(x); }).catch((x) => { if (!old) setE(x.message); });
    return () => { old = true; };
  }, [cur]);

  // jobs (decisions, integrations) run in the background worker: refresh shortly after each action
  const after = (said?: string) => { setMsg(said); setE(undefined); load(); setTimeout(() => { load(); reloadRuns(); }, 1500); };
  const start = async () => {
    try {
      let extra: Record<string, any> = {};
      if (startForm && !asJson) {
        const v = validate(startForm.schema.fields, startData, startForm.schema.pages);
        setStartErrs(v);
        if (Object.keys(v).length) return;
      } else extra = JSON.parse(vars || "{}");
      const c = await api.post<Case>("/api/cases", { processKey: v?.processKey ?? key, versionId: vid, test: true, title: `Test ${new Date().toLocaleTimeString()}`, vars: { ...(startForm && !asJson ? startData : {}), ...extra } });
      setCaseId(c.id); setE(undefined); reloadRuns(); setTimeout(() => load(c.id), 1500);
    } catch (x: any) { setE(x.message); }
  };
  const send = async (name: string, id: string) => {
    try { const r = await api.post<{ matched: number }>("/api/messages", { name, caseId: id }); after(); if (!r.matched) setE(t("No step is waiting for this message")); } catch (x: any) { setE(x.message); }
  };
  const waiting = all.flatMap((x) => (x.case.instance.tokens ?? []).filter((k) => k.wait === "message").map((k) => ({ k, x })));
  /** Which case a piece of work belongs to, when it is not the test case itself. */
  const whose = (x: View) => (x === view ? "" : `${t("Sub-case")} ${x.case.number}`);
  const who = (w: Work, x: View) => (w.assignee ? x.people?.[w.assignee] ?? w.assignee : roleText(w.role));

  // the first thing here is to start one; later a button beside the case brings it back
  const begin = <>
    {startForm && !asJson
      ? <FormRenderer fields={startForm.schema.fields} pages={startForm.schema.pages} data={startData} onChange={setStartData} errors={startErrs} />
      : <div className="dev-only"><Field label={t("Start data (JSON)")}><textarea className="mono" rows={4} value={vars} onChange={(x) => setVars(x.target.value)} /></Field></div>}
    {startForm && <div className="dev-only"><button className="link" onClick={() => setAsJson(!asJson)}>{asJson ? t("Start form") : t("Start data as JSON")}</button></div>}
    <button className="btn" onClick={start}>{t("Start test")}</button>
  </>;

  return (
    <div>
      <div className="page-head"><h1>{t("Test run")}</h1></div>
      <Err e={e} />
      {msg && <div className="ok">{msg}</div>}
      <div className={"studio-split" + (!c && !runs?.length ? " alone" : "")}>
        <div>
          {!c ? <section className="card"><h3>{t("New test case")}</h3>{begin}</section> : (
            <>
              <div className="case-head">
                <div className="kv1"><span>{t("Case")}</span><span>{c.number}</span></div>
                <div className="kv1"><span>{t("Status")}</span><Status s={c.status} /></div>
                <div className="kv1"><span>{t("Stage")}</span><span>{(() => { const x = (view?.stages ?? []).find((y) => y.key === c.stage); return x ? stageLabel(x) : c.stage ?? "-"; })()}</span></div>
              </div>
              <StageBar stages={view?.stages ?? []} />
              {all.flatMap((x) => (x.incidents ?? []).filter((i) => i.status === "open").map((i, k) => <div key={x.case.id + k} className="err">{[whose(x), i.nodeName, i.message].filter(Boolean).join(": ")}</div>))}
              {open.length > 1 && (
                <section className="card mt">
                  <h3>{t("Open work")}: {open.length}</h3>
                  <ul className="tr-work">
                    {open.map(({ w, x }) => <li key={w.id}><button className={w.id === cur ? "on" : ""} aria-pressed={w.id === cur} onClick={() => setAt(w.id)}>
                      <span>{w.name}</span><small>{[whose(x), who(w, x)].filter(Boolean).join(", ")}</small></button></li>)}
                  </ul>
                </section>
              )}
              {doing && open.filter(({ w }) => w.id === cur).map(({ w, x }) => (
                <section key={w.id} className="card mt tr-do">
                  <h3>{w.name} <span className="small muted">{[whose(x), who(w, x)].filter(Boolean).map((y) => `· ${y}`).join(" ")}</span></h3>
                  {w.note && <div className="tf-asked"><b>{x.people?.[w.noteBy ?? ""] ?? w.noteBy} {t("sent this back to be changed")}</b><p>{w.note}</p></div>}
                  {/* a tester does the work of anybody, also when it is given to somebody */}
                  {doing.work.id === w.id && <TaskForm key={w.id} work={doing.work} form={doing.form} vars={doing.vars} me={doing.work.assignee || me?.id || ""} back={doing.sendBack ?? undefined} reasons={doing.reasons} points={doing.points} corrected={doing.corrected} group={doing.group ?? undefined} others={doing.others} onDone={after} />}
                </section>
              ))}
              {waiting.length > 0 && (
                <section className="card mt">
                  <h3>{t("Waiting for a message")}</h3>
                  {waiting.map(({ k, x }) => <div key={k.id} className="tr-msg"><span>{k.message || k.node}{x !== view && <small className="muted">, {whose(x)}</small>}</span>
                    <button className="btn-o" onClick={() => send(k.message || k.node, x.case.id)}>{t("Send")}</button></div>)}
                </section>
              )}
              {v && <section className="card mt"><Viewer xml={v.bpmn} active={(c.instance.tokens ?? []).map((x) => x.node)} /></section>}
            </>
          )}
        </div>
        {(c || !!runs?.length) && <aside className="panel">
          {c && <button className="btn-o" onClick={() => { setCaseId(undefined); setView(undefined); setSubs([]); setStartData({}); }}>{t("New test case")}</button>}
          {c && <>
            <CaseData title="Case data" fields={view?.fields} vars={c.instance.vars} />
            <div className="dev-only"><div className="fld-l mt">{t("Variables")}</div>
            <pre className="code">{JSON.stringify(c.instance.vars, null, 2)}</pre>
            <div className="fld-l mt">{t("Tokens")}</div>
            <pre className="code">{JSON.stringify(c.instance.tokens, null, 2)}</pre></div>
          </>}
          {(runs ?? []).length > 0 && <>
            <div className="fld-l mt">{t("Previous runs")}</div>
            {(runs ?? []).slice(0, 8).map((r) => (
              <button key={r.id} className={"pal" + (r.id === caseId ? " on" : "")} onClick={() => setCaseId(r.id)}>{r.number}, {th(r.status)}, {dt(r.createdAt)}</button>
            ))}
          </>}
        </aside>}
      </div>
    </div>
  );
}
