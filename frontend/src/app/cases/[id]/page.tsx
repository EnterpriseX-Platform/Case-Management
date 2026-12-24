"use client";
// One case: first what happens now and what the reader can do (Lead), then its
// facts beside its history, and the data, files, discussion, related cases and
// flow on tabs. Supervisors can move steps and cancel. A case type may say what
// its head shows and which tabs there are (lib/casehead.ts).
import { stageLabel } from "@lowcode/core/tones";
import { useAbout } from "@/lib/app";
import Link from "@/components/TLink";
import { useOrgNames } from "@lowcode/core/orgs";
import { useParams } from "@/lib/nav";
import { useEffect, useRef, useState } from "react";
import { openedBy } from "@/lib/clock";
import { story } from "@/lib/story";
import { nameWords, roleWords } from "@/lib/words";
import { api, ActionView, Audit, Can, Case, CaseModel, CaseWait, DataFieldDef, EventRec, Form, GroupState, ProcessDef, Repeated, Screen, StageView, Version, Work } from "@/lib/api";
import { dt, fieldValue, loopLabel, overdue } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { shown } from "@lowcode/ui/Tone";
import { useDialog } from "@lowcode/ui/useDialog";
import { visited } from "@/lib/places";
import { useLoad } from "@lowcode/core/useLoad";
import { PinCase } from "@/components/AppNav";
import { has, useSession } from "@/lib/useSession";
import Dropdown from "@lowcode/ui/Dropdown";
import FormRenderer, { validate } from "@lowcode/forms/FormRenderer";
import Modal from "@lowcode/ui/Modal";
import Extra from "@/components/case/Extra";
import Head from "@/components/case/Head";
import Lead from "@/components/case/Lead";
import Manage from "@/components/case/Manage";
import Reopen from "@/components/case/Reopen";
import Rounds from "@/components/case/Rounds";
import Story from "@/components/case/Story";
import Nothing from "@/components/Nothing";
import { Viewer } from "@lowcode/flow/Bpmn";
import ScreenRenderer, { stepNames } from "@/components/ScreenRenderer";
import CaseChain from "@/components/CaseChain";
import CaseCopies from "@/components/CaseCopies";
import CaseData from "@/components/CaseData";
import CaseParts from "@/components/case/Parts";
import StageBar from "@/components/StageBar";
import { TABS as NAMES, tabCount, type HeadView, type TabView } from "@/lib/casehead";
import { said } from "@lowcode/core/said";
import { tx } from "@lowcode/core/text";
import { mayTake, useMyAccess } from "@/lib/access";
import CaseLetters from "@/components/CaseLetters";
import { CaseFiles } from "@/components/CaseFiles";
import { ScoreResult } from "@/components/Scores";
import ScoresTab, { answeredOf, scoresApart } from "@/components/case/ScoresTab";
import Talk from "@/components/Talk";
import { Err, Field, Page, Status } from "@/components/ui";

type Incident = { id: string; nodeName: string; message: string; status: string };
type CaseView = {
  case: Case; work: Work[]; audit: Audit[]; version: Version & { model?: CaseModel }; children: Case[]; incidents?: Incident[];
  stages?: StageView[]; actions?: ActionView[]; mine?: string[]; missing?: string[]; related?: Case[]; parent?: Case; events?: EventRec[];
  /** how many numbered copies were kept */ copies?: number; /** messages one may read */ talk?: number; /** scoring steps that are over */ scores?: GroupState[] | null; fields?: DataFieldDef[] | null; can?: Can; waits?: CaseWait[] | null; repeats?: Repeated[] | null; people?: Record<string, string> | null; /** names of the roles that stand in the work and the history */ roles?: Record<string, string> | null;
  /** as the case type names them, for this reader; anyTab: who manages the case reaches the others by their address */ head?: HeadView | null; tabs?: TabView[] | null; anyTab?: boolean;
  /** sent in on the web */ public?: { at: string; from: string; due?: string } | null;
};
const TABS = ["page", "data", "files", "related", "timeline", "talk", "scores", "copies", "flow"] as const;
type Tab = (typeof TABS)[number];

const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);

export default function CasePage() {
  useOrgNames();
  const { id } = useParams<{ id: string }>();
  const s = useSession();
  // Go encodes empty slices as null: normalise once here
  const mine = useMyAccess();
  const { data, error, reload } = useLoad(() => api.get<CaseView>(`/api/cases/${id}`).then((d) => ({
    ...d, work: d.work ?? [], audit: d.audit ?? [], children: d.children ?? [], incidents: d.incidents ?? [],
    stages: d.stages ?? [], actions: d.actions ?? [], missing: d.missing ?? [], related: d.related ?? [], events: d.events ?? [],
    case: { ...d.case, instance: { ...d.case.instance, tokens: d.case.instance.tokens ?? [], history: d.case.instance.history ?? [] } },
  })), [id]);
  useAbout(data?.case.processKey);
  // the page made for cases of this type, shown first
  const { data: page } = useLoad(() => api.get<Screen | null>(`/api/cases/${id}/page`).catch(() => null), [id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]));
  // the open tab stands in the address, so going back or a link opens it again
  const [picked, setPicked] = useState<Tab>(), [part, setPart] = useState<{ key: string; step?: string }>();
  const there = !!data;
  useEffect(() => { if (there) visited(id); }, [id, there]);
  useEffect(() => { const q = new URLSearchParams(location.search), p = q.get("part"); setPicked(TABS.find((x) => x === q.get("tab"))); setPart(p ? { key: p, step: q.get("step") ?? undefined } : undefined); }, [id]);
  const setTab = (x: Tab, to?: { key: string; step?: string }) => { setPicked(x); setPart(to); history.replaceState(history.state, "", `${location.pathname}?${new URLSearchParams({ tab: x, ...(to ? { part: to.key } : {}), ...(to?.step ? { step: to.step } : {}) })}`); };
  const apart = scoresApart(data?.scores);
  const named = data?.tabs?.filter((x) => x.key !== "page" || page !== null), may = (x?: Tab) => !data?.tabs || data.anyTab || data.tabs.some((y) => y.key === x);
  const asked = picked === "scores" && data && !named && !apart ? "data" : picked; // an address from before
  const tab: Tab | undefined = asked && may(asked) ? asked : named ? (named[0]?.key as Tab | undefined) : page ? "page" : "timeline";
  const dlg = useDialog();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [making, setMaking] = useState(false); // the document of the case
  const [action, setAction] = useState<ActionView>();
  const [aform, setAform] = useState<Form>();
  const [adata, setAdata] = useState<Record<string, any>>({});
  const [busy, setBusy] = useState(false), sending = useRef(false); // an action on its way is not sent twice
  const [aerr, setAerr] = useState<Record<string, string>>({});
  const [relate, setRelate] = useState("");
  useEffect(() => {
    setAform(undefined); setAdata({}); setAerr({});
    if (action?.formKey) api.get<Form>(`/api/forms/${action.formKey}`).then(setAform).catch(() => {});
  }, [action]);

  if (!data) return <Page title={t("Case")}><Err e={error} /></Page>;
  const c = data.case;
  const model = data.version.model;
  const sup = data.can?.manage ?? has(s, "cm:supervisor"); // the right of the app counts as well
  const running = c.status === "running";
  const nodes = Array.from(data.version.bpmn.matchAll(/<(userTask|manualTask|task)\s[^>]*id="([^"]+)"[^>]*name="([^"]*)"/g)).map((m) => ({ value: m[2], label: m[3] || t("A step without a name") }));
  const act = (p: Promise<unknown>, ok?: string) => p.then(() => { reload(); setE(undefined); if (ok) setMsg(ok); }).catch((x) => setE(x.message));
  const open = data.work.filter((w) => w.status === "open" || w.status === "claimed");
  // what the viewer can do right here: assigned to them, or open in one of their queues
  const mineNow = open.filter((w) => (data.mine ?? []).includes(w.id));
  const stageName = (k?: string) => { const x = model?.stages?.find((y) => y.key === k); return nameWords(x ? stageLabel(x) : k); };
  const summary = (model?.data ?? []).filter((f) => f.summary);
  const typeName = procs?.find((p) => p.key === c.processKey)?.name;
  // the system itself, and accounts that are gone, have no name
  const who = (u?: string) => (u ? data.people?.[u] ?? "" : "");
  const role = (r?: string) => (r && data.roles?.[r]) || roleWords(r);
  const steps = stepNames(data.version.bpmn);
  const waits = (c.instance.tokens ?? []).filter((x) => x.wait !== "join" && x.wait !== "call").map((x) => steps[x.node]).find(Boolean);
  const last = data.audit.find((a) => a.action === "case.cancel");

  const runAction = async () => {
    if (!action || sending.current) return;
    const fields = aform?.schema.fields ?? [];
    const v = validate(fields, adata, aform?.schema.pages);
    setAerr(v);
    if (Object.keys(v).length) return;
    sending.current = true; setBusy(true);
    try {
      const r = await api.post<Case>(`/api/cases/${c.id}/actions/${action.key}`, adata);
      setAction(undefined);
      setMsg(action.kind === "child" ? `${t("Child case opened")}: ${r.number}` : `${action.label}: ${t("done")}`);
      setE(undefined);
      reload();
    } catch (x: any) { setAerr({ _: x.message }); } finally { sending.current = false; setBusy(false); }
  };

  const told = story(data.audit, data.events ?? [], { fields: data.fields ?? model?.data ?? [], people: data.people ?? {}, steps, work: Object.fromEntries(data.work.map((w) => [w.id, w.name])),
    role, stage: stageName, value: (v, f) => fieldValue(v, f) });
  const kin = data.children.length + (data.related?.length ?? 0);
  const defs = data.fields ?? model?.data ?? [], head = data.head;
  const tools = ((sup && running) || (has(s, "cm:admin") && !c.erased)) && <div className="cs-tools"><h3>{t("For those in charge")}</h3>
    {sup && running && <Manage caseId={c.id} open={open} nodes={nodes} who={who} role={role} onDone={(ok) => { setE(undefined); setMsg(ok); reload(); }} />}
    {has(s, "cm:admin") && !c.erased && <button type="button" className="link" onClick={async () => {
      const why = await dlg.prompt(t(c.hold ? "End the legal hold" : "Put on legal hold"), t("Reason"));
      if (why) act(api.put(`/api/cases/${c.id}/hold`, { on: !c.hold, reason: why }));
    }}>{t(c.hold ? "End the legal hold" : "Put on legal hold")}</button>}</div>;
  const facts = (
    <aside className="cs-facts" aria-label={t("Facts of the case")}>
      <dl>
        {!(data.stages ?? []).length && stageName(c.stage) && <div><dt>{t("Stage")}</dt><dd>{stageName(c.stage)}</dd></div>}
        {summary.filter((f) => filled(c.instance.vars[f.key])).map((f) => <div key={f.key} className={["number", "money"].includes(f.type) ? "n" : ""}><dt>{f.label}</dt><dd>{shown(c.instance.vars[f.key], f)}</dd></div>)}
        {typeName && <div><dt>{t("Case type")}</dt><dd>{typeName}</dd></div>}
        <div><dt>{t("Opened by")}</dt><dd>{openedBy(c.createdBy, who(c.createdBy), data.audit)}{who(c.opener) && <span className="small">{t("For")} {who(c.opener)}</span>}<span className="small muted">{dt(c.createdAt)}</span></dd></div>
        {(c.reopened ?? []).map((x) => <div key={x.at}><dt>{t("Opened again")}</dt><dd>{dt(x.at)}{who(x.by) && <span className="small">{who(x.by)}</span>}{x.reason && <span className="small muted">{x.reason}</span>}</dd></div>)}
        {data.public && <div><dt>{t("Sent in on the web")}</dt><dd>{dt(data.public.at)}{data.public.from !== data.public.at && <span className="small muted">{t("Counts from")} {dt(data.public.from)}</span>}
          {data.public.due && <span className={"small " + (running && overdue(data.public.due) ? "late-t" : "muted")}>{t("Answer by")} {dt(data.public.due)}</span>}</dd></div>}
        {data.parent && <div><dt>{t("Parent case")}</dt><dd><Link href={`/cases/${data.parent.id}`}>{data.parent.title || data.parent.number}</Link></dd></div>}
        {c.continues && may("related") && <div><dt>{t("Continues an earlier case")}</dt><dd><button type="button" className="link" onClick={() => setTab("related")}>{t("Year by year")}</button></dd></div>}
      </dl>
      {tools}
    </aside>
  );

  const print = data.work.some((w) => w.formKey) && !c.erased && (data.can?.print ?? mayTake(mine, "print", c.processKey)) ? `/cases/${c.id}/print` : undefined;
  const buttons = <><PinCase id={c.id} me={s?.id} />{print && <Link className="btn-o" href={print}>{t("Print or save as PDF")}</Link>}</>;
  const report = () => { setMaking(true); api.download(`/api/cases/${c.id}/report`).then(() => setE(undefined)).catch((x) => setE(said(x))).finally(() => setMaking(false)); };
  const again = !running && !c.erased && <Reopen c={c} may={data.can?.reopen} stage={stageName} onDone={(ok) => { setMsg(ok); setE(undefined); reload(); }} />;
  // the steps the case type names stand for the bar of all stages
  const bar = head?.strip?.length ? [] : data.stages ?? [];
  // who looks after the case finds the tools although their tab is left out
  const toolsApart = named && !named.some((x) => x.key === "timeline" || x.key === "talk") && tab !== "timeline" && tab !== "talk";
  const answers = (
    <section className="card">
      {(data.fields ?? model?.data ?? []).some((f) => { const x = c.instance.vars?.[f.key]; return x !== undefined && x !== null && x !== "" && !(Array.isArray(x) && !x.length); }) ? <CaseData all fields={data.fields ?? model?.data} vars={c.instance.vars} />
        : <Nothing small title={t("Nothing has been filled in yet")}>{t("What people answer in the forms of this case stands here.")}</Nothing>}
    </section>
  );
  const inside = <>
      {dlg.node}
      <Err e={e ?? c.instance.error} />{msg && <div className="ok">{msg}</div>}
      {(data.incidents ?? []).filter((i) => i.status === "open").map((i) => (
        <div key={i.id} className="err"><span>{t("The system could not go on at")} “{i.nodeName}”.{sup && <> {i.message} <Link href="/incidents">{t("Look at the incident")}</Link></>}</span></div>
      ))}

      {c.erased && <div className="warn">{t("The data of this case was destroyed on")} {dt(c.erased.at)}: {c.erased.reason}</div>}
      {c.hold && <div className="warn">{t("Legal hold: this case must not be destroyed.")} {c.hold.reason}</div>}

      {head && <Head h={head} c={c} stages={data.stages ?? []} fields={defs} mine={running ? mineNow : []} actions={data.actions ?? []} onAct={setAction} print={print} onReport={report} busy={making} tools={buttons} closed={again} />}
      {head?.actions && !running && c.status !== "completed" && last?.data?.reason ? <div className="warn">{t("This case was cancelled")} {dt(last.at)}: {String(last.data.reason)}</div> : null}
      {head?.actions ? bar.length > 0 && <section className="card"><StageBar stages={bar} /></section> : <Lead c={c} open={open} mine={mineNow} who={who} role={role} stages={bar} actions={data.actions ?? []} waits={data.waits ?? (waits ? [{ node: "", name: waits, kind: "system" }] : [])} rounds={data.repeats ?? []}
        kids={data.children.filter((k) => k.status === "running").length}
        why={last?.data?.reason ? String(last.data.reason) : undefined} ended={running ? undefined : last?.at ?? c.updatedAt} onAct={setAction} closed={again} onTalk={!may("talk") ? undefined : () => { setTab("talk"); requestAnimationFrame(() => document.querySelector(".tabs")?.scrollIntoView({ block: "start" })); }} />}

      {(data.can?.extra || data.work.some((w) => w.extra)) && <Extra caseId={c.id} at={c.updatedAt} onDone={(ok) => { setMsg(ok); setE(undefined); reload(); }} />}

      {!!data.repeats?.length && <Rounds list={data.repeats} mine={data.mine ?? []} />}

      {(data.missing ?? []).length > 0 && running && <div className="warn">{t("Missing data")}: {data.missing!.join(", ")}</div>}

      {(!named || named.length > 1) && <div className="tabs">
        {(named ? named.map((x) => [x.key, (tx(x.label) || t(NAMES.find((y) => y.value === x.key)?.label ?? x.key)) + tabCount(x)]) as [Tab, string][] : [...(page ? [["page", t("Overview")]] : []), ["timeline", t("History")], ["data", t("Data")], ["files", t("Files")], ["talk", `${t("Discussion")}${data.talk ? ` (${data.talk})` : ""}`],
          ...(apart ? [["scores", `${t("Scores of the group")}${answeredOf(data.scores) && ` (${answeredOf(data.scores)})`}`]] : []), ["related", `${t("Related")}${kin ? ` (${kin})` : ""}`], ...(data.copies ? [["copies", `${t("Copies kept")} (${data.copies})`]] : []), ["flow", t("Flow diagram")]] as [Tab, string][]).map(([k, label]) => (
          <button key={k} type="button" aria-pressed={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{label}</button>
        ))}
      </div>}

      {tab === "page" && page && <ScreenRenderer screen={page} ctx={{ c, version: data.version, audit: data.audit, children: data.children, vars: c.instance.vars, fields: data.fields, people: data.people ?? undefined, events: data.events, toPart: may("data") ? (key, step) => { setTab("data", { key, step }); requestAnimationFrame(() => document.querySelector(".tabs")?.scrollIntoView({ block: "start" })); } : null }} />}

      {tab === "scores" && (data.scores?.some((g) => g.score) ? <ScoresTab list={data.scores} mine={mineNow} /> : <section className="card"><Nothing small title={t("There are no points to read yet")} /></section>)}
      {tab === "data" && !apart && !named?.some((x) => x.key === "scores") && (data.scores ?? []).map((g, i) => g.score && <section key={i} className="card"><h3>{g.step}</h3><ScoreResult s={g.score} /></section>)}
      {tab === "data" && (part || named) && <CaseParts key={part?.step ?? ""} caseId={c.id} at={part} fields={defs} vars={c.instance.vars} plain={answers} />}
      {tab === "data" && !part && !named && answers}

      {tab === "files" && <><CaseLetters caseId={c.id} /><CaseFiles caseId={c.id} canUpload={!c.erased} mayDelete={data.can?.delete ?? mayTake(mine, "delete", c.processKey)} /></>}

      {tab === "related" && (
        <section className="card">
          <CaseChain caseId={c.id} quiet />
          {!kin && <Nothing small title={t("No other case belongs to this one")}>{t("Link a case that one should read together with this one. Its number is enough.")}</Nothing>}
          {data.children.length > 0 && <><h3>{t("Sub-cases")}</h3>
            <table className="tbl"><thead><tr><th>{t("Case")}</th><th>{t("Status")}</th></tr></thead>
              <tbody>{data.children.map((k) => <tr key={k.id}><td><Link href={`/cases/${k.id}`}>{k.title || k.number}</Link><div className="small muted">{k.number}</div></td><td><Status s={k.status} /></td></tr>)}</tbody></table></>}
          {!!data.related?.length && <><h3 className="mt">{t("Related cases")}</h3>
            <table className="tbl"><thead><tr><th>{t("Case")}</th><th>{t("Status")}</th><th><span className="sr">{t("Action")}</span></th></tr></thead><tbody>{data.related.map((k) => (
              <tr key={k.id}><td><Link href={`/cases/${k.id}`}>{k.title || k.number}</Link><div className="small muted">{k.number}</div></td><td><Status s={k.status} /></td>
                <td className="r"><button type="button" className="link danger" onClick={() => act(api.post(`/api/cases/${c.id}/related`, { other: k.id, link: false }))}>{t("Unlink")}</button></td></tr>
            ))}</tbody></table></>}
          <form className="cs-link" onSubmit={(x) => { x.preventDefault(); act(api.post(`/api/cases/${c.id}/related`, { other: relate.trim(), link: true })).then(() => setRelate("")); }}>
            <Field label={t("Link a case by its number")}><input value={relate} onChange={(x) => setRelate(x.target.value)} /></Field>
            <button className="btn-o" disabled={!relate.trim()}>{t("Link case")}</button>
          </form>
        </section>
      )}

      {(tab === "timeline" || tab === "talk") && <div className="cs-2">
        {facts}
        {tab === "timeline" ? <Story list={told} who={who} /> : <section className="card"><Talk caseId={c.id} /></section>}
      </div>}

      {tab === "copies" && <CaseCopies caseId={c.id} />}

      {tab === "flow" && (
        <section className="card">
          <Viewer xml={data.version.bpmn} active={(c.instance.tokens ?? []).map((x) => x.node)}
            done={Array.from(new Set(c.instance.history.filter((h) => h.event === "leave" || h.event === "enter").map((h) => h.node)))} />
        </section>
      )}

      {toolsApart && tools && <section className="card">{tools}</section>}

      {action && (
        <Modal title={action.label} onClose={() => setAction(undefined)} footer={<>
          <button className="btn-o" style={{ border: 0, background: "var(--cds-button-secondary)", color: "#fff" }} onClick={() => setAction(undefined)}>{t("Cancel")}</button>
          <button className={action.kind === "stage" ? "btn danger-fill" : "btn"} disabled={busy} onClick={runAction}>{action.label}</button>
        </>}>
          {action.kind === "stage" && <p>{t("The case moves to stage")} <b>{stageName(action.target)}</b>. {t("Open work in the current stage is cancelled.")}</p>}
          {action.kind === "child" && <p>{t("A new case is opened and linked to this one.")}</p>}
          {aform && <FormRenderer fields={aform.schema.fields} pages={aform.schema.pages} data={adata} onChange={setAdata} errors={aerr} />}
          {aerr._ && <div className="err">{aerr._}</div>}
        </Modal>
      )}
  </>;
  return head ? <div className="page">{inside}</div> : <Page title={c.title || c.number} over={c.title ? c.number : undefined} actions={buttons}>{inside}</Page>;
}
