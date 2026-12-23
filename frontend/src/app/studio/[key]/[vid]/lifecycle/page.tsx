"use client";
// Lifecycle designer (business mode): stages as columns, steps as cards.
// Drag cards between stages; the BPMN flow, stage mapping and step screens
// are generated on save.
import { useParams } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, CaseModel, Form, Lifecycle, LCStage, LCStep, ProcessDef, Queue, Step as FlowStep, Version } from "@/lib/api";
import { amountFields, fieldFromData, peopleFields, rowFields } from "@/lib/datafields";
import { dur } from "@/lib/format";
import { slugKey } from "@/lib/keys";
import { nodeId, Problem, problemText, stepOf, whyText } from "@/lib/problems";
import { CHECKED, readiness as readiness_ } from "@/lib/readiness";
import { t } from "@/lib/i18n";
import { useAskedStep } from "@/lib/useAskedStep";
import { useLoad } from "@/lib/useLoad";
import Dropdown from "@/components/Dropdown";
import DurPicker from "@/components/DurPicker";
import { Viewer } from "@/components/Bpmn";
import { CondPicker, pickFields } from "@/components/Pickers";
import { panelWords } from "@/lib/panel";
import GroupStep from "@/components/GroupStep";
import NotSame from "@/components/NotSame";
import { useUnsaved } from "@/components/useUnsaved";
import { Err, Field } from "@/components/ui";

const KINDS: { value: LCStep["kind"]; label: string }[] = [
  { value: "task", label: "Task (fill a form)" }, { value: "approval", label: "Approval" },
  { value: "automation", label: "Automation (call a system)" }, { value: "decision", label: "Decision table" },
  { value: "wait", label: "Wait for a message" }, { value: "timer", label: "Wait for a time" }, { value: "child", label: "Sub-case" },
];
const kindLabel = (k: string) => t(KINDS.find((x) => x.value === k)?.label ?? k);
const SLA = ["PT4H", "PT8H", "P1D", "P3D", "P5D", "P7D", "P14D", "P30D"];
const bid = nodeId;
const people = (k: string) => k === "task" || k === "approval"; // steps people do
const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "step";

export default function LifecyclePage() {
  const { key, vid } = useParams<{ key: string; vid: string }>();
  const { data: proc, reload: reloadProc } = useLoad(() => api.get<ProcessDef>(`/api/processes/${key}`), [key]);
  const simple = proc?.flowType === "simple";
  const { data: v, reload: reloadV } = useLoad(() => api.get<Version>(`/api/versions/${vid}`), [vid]);
  const { data: loaded } = useLoad(() => api.get<Lifecycle>(`/api/versions/${vid}/lifecycle`), [vid]);
  const { data: model } = useLoad(() => api.get<CaseModel>(`/api/versions/${vid}/model`), [vid]);
  const { data: forms, reload: reloadForms } = useLoad(() => api.get<Form[]>("/api/forms"));
  const { data: roleNames } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  const [mkForm, setMkForm] = useState<string[] | null>(null);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: routed, reload: reloadRouted } = useLoad(() => api.get<FlowStep[]>(`/api/versions/${vid}/steps`).catch(() => [] as FlowStep[]), [vid]);
  // what the server finds in the saved flow; an older server does not know the question
  const { data: found, reload: reloadFound } = useLoad(() => api.get<Problem[]>(`/api/versions/${vid}/problems`).catch(() => [] as Problem[]), [vid]);
  const [l, setL] = useState<Lifecycle>({ stages: [] });
  const [sel, setSel] = useState<{ s: number; i: number } | null>(null);
  const [drag, setDrag] = useState<{ s: number; i: number } | null>(null);
  const [over, setOver] = useState<number | null>(null);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [dirty, setDirty] = useState(false);
  useEffect(() => { if (loaded) setL({ ...loaded, stages: loaded.stages ?? [] }); }, [loaded]);
  useEffect(() => setMkForm(null), [sel?.s, sel?.i]);
  const unsaved = useUnsaved(dirty);
  /** Selects the step a part of the flow belongs to. */
  const openNode = (node: string) => {
    const k = stepOf(node, l.stages.flatMap((x) => x.steps.map((y) => y.key)));
    const s = l.stages.findIndex((x) => x.steps.some((y) => y.key === k));
    if (s >= 0) setSel({ s, i: l.stages[s].steps.findIndex((y) => y.key === k) });
  };
  useAskedStep(l.stages.length > 0, openNode);

  const draft = v?.status === "draft" && !l.detached;
  const upd = (next: Lifecycle) => { setL(next); setDirty(true); setMsg(undefined); };
  const setStage = (si: number, p: Partial<LCStage>) => upd({ ...l, stages: l.stages.map((x, j) => (j === si ? { ...x, ...p } : x)) });
  const setStep = (p: Partial<LCStep>) => sel && upd({ ...l, stages: l.stages.map((x, j) => j !== sel.s ? x : { ...x, steps: x.steps.map((y, k) => (k === sel.i ? { ...y, ...p } : y)) }) });
  const allKeys = () => new Set(l.stages.flatMap((s) => [s.key, ...s.steps.map((x) => x.key)]));
  const uniq = (base: string) => { const ks = allKeys(); let k = base, n = 2; while (ks.has(k)) k = `${base}-${n++}`; return k; };
  const addStep = (si: number) => {
    const key = uniq("step");
    const st = l.stages[si];
    upd({ ...l, stages: l.stages.map((x, j) => (j === si ? { ...x, steps: [...x.steps, { key, name: t("New step"), kind: "task" as const }] } : x)) });
    setSel({ s: si, i: st.steps.length });
  };
  const addStage = (kind: LCStage["kind"]) => {
    const key = uniq(kind === "primary" ? "stage" : kind);
    const stages = l.stages.slice();
    const res = stages.findIndex((x) => x.kind !== "primary");
    const st: LCStage = { key, name: kind === "alternate" ? t("Alternate stage") : t("New stage"), kind, steps: [] };
    if (kind === "primary" && res >= 0) stages.splice(res, 0, st); else stages.push(st);
    upd({ ...l, stages });
  };
  const dropOn = (si: number, idx?: number) => {
    if (!drag) return;
    const stages = l.stages.map((x) => ({ ...x, steps: x.steps.slice() }));
    const [step] = stages[drag.s].steps.splice(drag.i, 1);
    const at = idx ?? stages[si].steps.length;
    stages[si].steps.splice(drag.s === si && drag.i < at ? at - 1 : at, 0, step);
    upd({ ...l, stages });
    setDrag(null); setOver(null); setSel(null);
  };
  const shift = (d: number) => {
    if (!sel) return;
    const stages = l.stages.map((x) => ({ ...x, steps: x.steps.slice() }));
    const steps = stages[sel.s].steps;
    const j = sel.i + d;
    [steps[sel.i], steps[j]] = [steps[j], steps[sel.i]];
    upd({ ...l, stages });
    setSel({ s: sel.s, i: j });
  };
  const moveTo = (to: number) => {
    if (!sel || to === sel.s) return;
    const stages = l.stages.map((x) => ({ ...x, steps: x.steps.slice() }));
    const [st] = stages[sel.s].steps.splice(sel.i, 1);
    stages[to].steps.push(st);
    upd({ ...l, stages });
    setSel({ s: to, i: stages[to].steps.length - 1 });
    setDrag(null);
  };
  const save = async () => {
    try {
      const r = await api.put<{ version: Version; warnings: string[] }>(`/api/versions/${vid}/lifecycle`, l);
      setMsg(t("Saved") + " · " + t("flow regenerated") + (r.warnings?.length ? ` · ${r.warnings.join("; ")}` : ""));
      setE(undefined); setDirty(false); reloadV(); reloadRouted(); reloadFound();
    } catch (x: any) { setE(whyText(x.message)); }
  };

  // what conditions can ask about: case data, the forms used here and how approvals ended
  const all = l.stages.flatMap((x) => x.steps);
  const usedForms = all.map((x) => forms?.find((f) => f.key === x.form));
  const picks = pickFields(model, usedForms, all.filter((x) => x.kind === "approval")
    .map((x) => ({ value: x.decisionField || `${bid(x.key)}_approved`, label: `${t("Outcome of")} ${x.name}`, type: "boolean", options: [{ value: "true", label: t("Approved") }, { value: "false", label: t("Rejected") }] })));
  const step = sel ? l.stages[sel.s]?.steps[sel.i] : undefined;
  const readiness = [...readiness_(l, routed ?? undefined),
    { ok: !dirty, text: dirty ? t("There are unsaved changes") : t("All changes are saved") },
  ];
  const labelOf = (k: string) => model?.data.find((f) => f.key === k)?.label ?? k;
  // the server looks at the saved flow, the list above at what is on the screen
  const listed = new Set(readiness.flatMap((r) => r.steps?.map((x) => x.node) ?? []));
  const problems = (found ?? []).filter((p) => !CHECKED.includes(p.code) || (!dirty && !listed.has(p.node ?? "")));
  // roles people already have, roles queues serve, and roles used in this lifecycle
  const roleOpts = Array.from(new Set([
    ...(roleNames ?? []), ...(queues ?? []).flatMap((q) => q.roles ?? []),
    ...l.stages.flatMap((x) => x.steps.map((y) => y.role ?? "")),
  ].filter((r) => r && !r.startsWith("queue:")))).sort().map((r) => ({ value: r, label: r }));
  const caseFields = model?.data ?? [];
  // chosen later on Screens & routing: that is what counts, so it is told here
  const put = step && !dirty ? routed?.find((x) => x.nodeId === bid(step.key))?.binding : undefined;
  const elsewhere = (now?: string, there?: string, words = there) => (there && there !== now ? `${t("Set on Screens & routing")}: ${words}` : undefined);
  const freeKey = () => slugKey(`${v!.processKey}-${step!.key}`, "form", forms!.map((f) => f.key)); // never writes over another form
  const createForm = async () => {
    if (!step || !mkForm?.length || !v || !forms) return;
    const key = freeKey();
    const fields = mkForm.map((k) => caseFields.find((f) => f.key === k)!).filter(Boolean).map(fieldFromData);
    try {
      await api.put(`/api/forms/${key}`, { key, name: step.name, schema: { fields } });
      setStep({ form: key });
      setMkForm(null);
      reloadForms();
    } catch (x: any) { setE(whyText(x.message)); }
  };
  // a generic approval form: the decision comes from the Approve / Reject buttons
  const createApprovalForm = async () => {
    if (!step || !v || !forms) return;
    const key = freeKey();
    try {
      await api.put(`/api/forms/${key}`, { key, name: step.name, schema: { fields: [{ key: "comment", label: t("Comment"), type: "textarea" }] } });
      setStep({ form: key });
      reloadForms();
    } catch (x: any) { setE(whyText(x.message)); }
  };
  const targets = [{ value: "end", label: t("End the case (rejected)") }, ...l.stages.filter((x) => x.kind !== "resolution").map((x) => ({ value: x.key, label: `${t("Stage")}: ${x.name}` })),
    ...l.stages.flatMap((x) => x.steps).filter((x) => x.key !== step?.key).map((x) => ({ value: x.key, label: `${t("Step")}: ${x.name}` }))];

  return (
    <div>
      {unsaved}
      <div className="page-head">
        <h1>{t(simple ? "Steps" : "Lifecycle")}</h1>
        <div className="actions">
          {simple && <button className="btn-o" onClick={() => api.put(`/api/processes/${key}`, { flowType: "stages" }).then(reloadProc).catch((x) => setE(x.message))}>{t("Turn into stages")}</button>}
          {draft && <>{!simple && <><button className="btn-o" onClick={() => addStage("primary")}>{t("Add stage")}</button>
            <button className="btn-o" onClick={() => addStage("alternate")}>{t("Add alternate stage")}</button></>}
            <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button></>}
        </div>
      </div>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      {l.detached && <div className="warn">{t("The flow was edited in developer mode. Edit it in BPMN flow.")}</div>}
      {v && v.status !== "draft" && <div className="warn">{t("This version cannot be edited. Copy it to a new version.")}</div>}

      <div className={"studio-split" + (!draft && !step ? " alone" : "")}>
        <div>
        <div className={"board" + (simple ? " board-simple" : "")}>
          {l.stages.map((st, si) => simple && st.kind !== "primary" ? null : (
            <div key={st.key} className={`lane lane-${st.kind}`}>
              <div className="lane-head">
                <input value={st.name} disabled={!draft} onChange={(x) => setStage(si, { name: x.target.value })} aria-label={t("Stage name")} />
                <div className="small muted">{t(st.kind === "primary" ? "Primary" : st.kind === "alternate" ? "Alternate" : "Resolution")}
                  {st.sla ? ` · SLA ${dur(st.sla)}` : ""}</div>
                {draft && st.kind !== "resolution" && (
                  <div className="row2">
                    <DurPicker list={SLA} value={st.sla} onChange={(x) => setStage(si, { sla: x })} placeholder={t("Stage SLA")} />
                    <button className="link danger" onClick={() => { upd({ ...l, stages: l.stages.filter((_, j) => j !== si) }); setSel(null); }}>{t("Remove")}</button>
                  </div>
                )}
              </div>
              {st.kind !== "resolution" && (
                <div className={"lane-steps" + (over === si ? " over" : "")}
                  onDragOver={(x) => { if (drag) { x.preventDefault(); setOver(si); } }}
                  onDragLeave={() => setOver(null)} onDrop={() => dropOn(si)}>
                  {st.steps.map((sp, i) => (
                    <div key={sp.key} className={"card-step" + (sp.with && i > 0 ? " with" : "") + (sel?.s === si && sel.i === i ? " on" : "")} draggable={draft}
                      onDragStart={() => setDrag({ s: si, i })} onDragEnd={() => { setDrag(null); setOver(null); }}
                      onDrop={(x) => { x.stopPropagation(); dropOn(si, i); }} onClick={() => setSel({ s: si, i })}>
                      <span className="kind">{kindLabel(sp.kind)}</span>
                      <span>{sp.name}</span>
                      <span className="small muted">{[people(sp.kind) && sp.group ? panelWords(sp.group) : sp.role, sp.sla && `SLA ${dur(sp.sla)}`, sp.when && t("conditional"), sp.with && i > 0 && t("at the same time")].filter(Boolean).join(" · ")}</span>
                    </div>
                  ))}
                  {draft && <button className="add-step" onClick={() => addStep(si)}>+ {t("Add step")}</button>}
                </div>
              )}
              {st.kind === "resolution" && <div className="lane-steps small muted">{t("Resolution")}</div>}
            </div>
          ))}
        </div>
      {v && <section className="card mt"><h3>{t("Generated flow")}</h3><Viewer xml={v.bpmn} active={step ? [step.key.replace(/-/g, "_")] : []} /></section>}
        </div>

        {(draft || step) && <aside className="panel">
          {step ? (
            <>
              <h3>{t("Step")}</h3>
              <Field label={t("Name")}><input value={step.name} disabled={!draft} onChange={(x) => setStep({ name: x.target.value })} /></Field>
              <Field label={t("Type")}><Dropdown options={KINDS.map((k) => ({ value: k.value, label: t(k.label) }))} value={step.kind} disabled={!draft} onChange={(k) => setStep({ kind: k })} /></Field>
              {people(step.kind) && <>
                {!step.group && <>
                  <Field label={t("Role")} hint={elsewhere(step.role, put?.role)}><Dropdown options={roleOpts} value={step.role} allowCustom disabled={!draft} onChange={(x) => setStep({ role: x })} placeholder="—" /></Field>
                  <Field label={t("Not given to")}><NotSame value={step.notSame} disabled={!draft} onChange={(notSame) => setStep({ notSame })} /></Field>
                </>}
                {!step.url && <label className="chk"><input type="checkbox" checked={!!step.confirm} disabled={!draft} onChange={(x) => setStep({ confirm: x.target.checked || undefined })} /><span>{t("Ask who sends it to confirm again that it is them")}</span></label>}
                {!step.multi && <div className="fld"><div className="fld-l">{t("How it is decided")}</div>
                <GroupStep key={step.key} id={bid(step.key)} panel={step.group} sendBack={step.sendBack} roles={roleOpts.map((r) => r.value)} fields={picks} people={peopleFields(model, usedForms)} amounts={amountFields(model)} disabled={!draft}
                  outcome={step.kind === "approval" ? step.decisionField || `${bid(step.key)}_approved` : undefined}
                  earlier={l.stages.flatMap((x) => x.steps).filter((x) => x.key !== step.key && people(x.kind) && !x.group && !x.multi).map((x) => ({ value: x.key, label: x.name }))}
                  onPanel={(group) => setStep({ group, ...(group ? { notSame: undefined } : {}) })} onSendBack={(sendBack) => setStep({ sendBack })} /></div>}
                <Field label={t("Form")} hint={elsewhere(step.form, put?.formKey, forms?.find((f) => f.key === put?.formKey)?.name)}><Dropdown options={(forms ?? []).map((f) => ({ value: f.key, label: f.name, hint: f.key }))} value={step.form} disabled={!draft} onChange={(x) => setStep({ form: x })} placeholder="—" /></Field>
                {draft && step.kind === "approval" && !step.form && mkForm === null && <button className="link" onClick={createApprovalForm}>{t("Create approval form")}</button>}
                {draft && caseFields.length > 0 && (mkForm === null
                  ? <button className="link" onClick={() => setMkForm(step.kind === "approval" && step.decisionField ? [step.decisionField] : [])}>{t("Create form from case data")}</button>
                  : <div className="mk-form">
                      <div className="small muted">{t("Fields on the form")}</div>
                      {caseFields.map((f) => (
                        <label key={f.key} className="chk">
                          <input type="checkbox" checked={mkForm.includes(f.key)}
                            onChange={(x) => setMkForm(x.target.checked ? [...mkForm, f.key] : mkForm.filter((k) => k !== f.key))} />
                          <span>{f.label}</span>
                        </label>
                      ))}
                      <div className="bar"><button className="btn-s" disabled={!mkForm.length} onClick={createForm}>{t("Create form")}</button><button className="link" onClick={() => setMkForm(null)}>{t("Cancel")}</button></div>
                    </div>)}
                <Field label="SLA" hint={elsewhere(step.sla, put?.sla, dur(put?.sla))}><DurPicker key={step.key} list={SLA} value={step.sla} disabled={!draft} onChange={(x) => setStep({ sla: x })} /></Field>
              </>}
              {step.kind === "approval" && <>
                <Field label={t("When rejected, go to")}><Dropdown options={targets} value={step.onReject ?? "end"} disabled={!draft} onChange={(x) => setStep({ onReject: x })} /></Field>
              </>}
              {step.kind === "automation" && <Field label={t("Integration")}><Dropdown options={(model?.connectors ?? []).map((c) => ({ value: c.key, label: c.name }))} value={step.connector} disabled={!draft} onChange={(x) => setStep({ connector: x })} /></Field>}
              {step.kind === "decision" && <Field label={t("Decision table")}><Dropdown options={(model?.decisions ?? []).map((d) => ({ value: d.key, label: d.name }))} value={step.decision} disabled={!draft} onChange={(x) => setStep({ decision: x })} /></Field>}
              {step.kind === "wait" && <Field label={t("Message name")}><input value={step.message ?? ""} disabled={!draft} onChange={(x) => setStep({ message: x.target.value })} /></Field>}
              {step.kind === "timer" && <Field label={t("Wait")}><DurPicker key={step.key} list={SLA} value={step.sla || "P1D"} disabled={!draft} onChange={(x) => setStep({ sla: x })} /></Field>}
              {step.kind === "child" && <Field label={t("Case type")}><Dropdown options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} value={step.caseType} disabled={!draft} onChange={(x) => setStep({ caseType: x })} /></Field>}
              {step.kind === "child" && <Field label={t("One sub-case per row of")} hint={step.multi ? t("Each sub-case starts with the values of its row.") : undefined}><Dropdown options={rowFields(model, true)} fmt={labelOf} value={step.multi} disabled={!draft} onChange={(x) => setStep({ multi: x || undefined })} placeholder="Only one sub-case" /></Field>}
              <div className="fld"><div className="fld-l">{t("Only when")}</div><CondPicker key={step.key} expr={step.when} fields={picks} disabled={!draft} onChange={(when) => setStep({ when })} /></div>
              <details key={`more-${step.key}`} className="more" open={!!step.multi || !!step.decisionField || !!step.with || undefined}><summary>{t("More settings")}</summary>
              {sel!.i > 0 && <label className="chk"><input type="checkbox" disabled={!draft} checked={!!step.with} onChange={(x) => setStep({ with: x.target.checked || undefined })} />
                <span>{t("At the same time as the step before")}{step.with && <small className="muted">{t("The case goes on when all of them are done.")}</small>}</span></label>}
                {people(step.kind) && !step.group && <Field label={t("One task per item of")}><Dropdown options={rowFields(model)} fmt={labelOf} value={step.multi} disabled={!draft} onChange={(x) => setStep({ multi: x || undefined })} placeholder="—" /></Field>}
                {step.kind === "approval" && <Field label={t("Outcome is kept in")}>
                    <Dropdown options={caseFields.filter((f) => f.type === "boolean").map((f) => ({ value: f.key, label: f.label }))} fmt={labelOf} value={step.decisionField} disabled={!draft} onChange={(x) => setStep({ decisionField: x })} placeholder="The outcome of this step" /></Field>}
              {draft && <>
                <Field label={t("Stage")}><Dropdown options={l.stages.map((x, j) => ({ value: String(j), label: x.name, kind: x.kind })).filter((x) => x.kind !== "resolution")} value={String(sel!.s)}
                  onChange={(j) => j && moveTo(Number(j))} /></Field>
                <div className="bar" style={{ marginTop: 0, marginBottom: 16 }}>
                  <button className="btn-s" disabled={sel!.i === 0} onClick={() => shift(-1)}>{t("Up")}</button>
                  <button className="btn-s" disabled={sel!.i >= l.stages[sel!.s].steps.length - 1} onClick={() => shift(1)}>{t("Down")}</button>
                </div>
              </>}
              <div className="dev-only"><Field label={t("Key")}><input className="mono" value={step.key} disabled={!draft} onChange={(x) => setStep({ key: slug(x.target.value) })} /></Field></div>
              </details>
              {draft && <button className="btn-s danger" onClick={() => { upd({ ...l, stages: l.stages.map((x, j) => j !== sel!.s ? x : { ...x, steps: x.steps.filter((_, k) => k !== sel!.i) }) }); setSel(null); }}>{t("Remove step")}</button>}
            </>
          ) : (
            <>
              <h3>{t("Before submitting")}</h3>
              <ul className="checklist">
                {readiness.map((r, i) => <li key={i} className={r.ok ? "" : "todo"}><span>{r.text}{r.steps?.map((x) => <button key={x.node} className="link" onClick={() => openNode(x.node)}>{x.name}</button>)}</span></li>)}
                {problems.map((p, i) => <li key={`p${i}`} className="todo">{p.node && stepOf(p.node, all.map((x) => x.key)) ? <button className="link" onClick={() => openNode(p.node!)}>{problemText(p)}</button> : problemText(p)}</li>)}
              </ul>
            </>
          )}
        </aside>}
      </div>
    </div>
  );
}
