"use client";
// App Studio home: one tile row per case type (app); create a new app.
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useState } from "react";
import { api, ProcessDef, Version } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { Err, Field, Page, Status } from "@/components/ui";
import DropZone from "@/components/DropZone";

const BLANK = `<?xml version="1.0" encoding="UTF-8"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p"><startEvent id="start"/><endEvent id="end"/><sequenceFlow id="f1" sourceRef="start" targetRef="end"/></process></definitions>`;
// a diagram app starts with start → one task → end, laid out so the editor shows it
const DIAGRAM = `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" xmlns:di="http://www.omg.org/spec/DD/20100524/DI" id="defs" targetNamespace="http://bpmn.io/schema/bpmn">
<process id="p" isExecutable="true"><startEvent id="start"/><userTask id="task_1" name="First step"/><endEvent id="end"/>
<sequenceFlow id="f1" sourceRef="start" targetRef="task_1"/><sequenceFlow id="f2" sourceRef="task_1" targetRef="end"/></process>
<bpmndi:BPMNDiagram id="d"><bpmndi:BPMNPlane id="pl" bpmnElement="p">
<bpmndi:BPMNShape id="start_di" bpmnElement="start"><dc:Bounds x="100" y="122" width="36" height="36"/></bpmndi:BPMNShape>
<bpmndi:BPMNShape id="task_1_di" bpmnElement="task_1"><dc:Bounds x="200" y="100" width="160" height="80"/></bpmndi:BPMNShape>
<bpmndi:BPMNShape id="end_di" bpmnElement="end"><dc:Bounds x="430" y="122" width="36" height="36"/></bpmndi:BPMNShape>
<bpmndi:BPMNEdge id="f1_di" bpmnElement="f1"><di:waypoint x="136" y="140"/><di:waypoint x="200" y="140"/></bpmndi:BPMNEdge>
<bpmndi:BPMNEdge id="f2_di" bpmnElement="f2"><di:waypoint x="360" y="140"/><di:waypoint x="430" y="140"/></bpmndi:BPMNEdge>
</bpmndi:BPMNPlane></bpmndi:BPMNDiagram></definitions>`;
const SIMPLE = {
  stages: [
    { key: "steps", name: "Steps", kind: "primary", steps: [{ key: "fill-in", name: "Fill in", kind: "task" }, { key: "approve", name: "Approve", kind: "approval", onReject: "end" }] },
    { key: "done", name: "Done", kind: "resolution", steps: [] },
  ],
};
type FlowType = "stages" | "diagram" | "simple";
const TYPES: { k: FlowType; name: string; text: string; best: string[] }[] = [
  { k: "stages", name: "Stages", text: "A case moves through stages; each stage holds the steps people and systems do.", best: ["Requests, claims, applications", "No diagram skills needed", "Approvals, SLAs and sub-cases built in"] },
  { k: "diagram", name: "Diagram", text: "Draw the process with BPMN 2.0: gateways, events, timers, lanes. Exports and imports BPMN files.", best: ["Detailed, multi-team processes", "Gateways, events, timers, sub-processes", "Import / export BPMN 2.0"] },
  { k: "simple", name: "Simple steps", text: "A straight list of steps: fill in, approve, done. Can be turned into stages later.", best: ["Small internal requests", "Ready in a few minutes"] },
];
const Preview = ({ k }: { k: FlowType }) => k === "stages" ? (
  <svg viewBox="0 0 260 110"><g fill="none" stroke="currentColor" opacity=".55"><path d="M6 8h66l10 12-10 12H6z"/><path d="M90 8h66l10 12-10 12H90z"/><path d="M174 8h66l10 12-10 12h-66z"/></g>
    <g fill="none" stroke="currentColor" opacity=".35"><rect x="10" y="44" width="62" height="22"/><rect x="94" y="44" width="62" height="22"/><rect x="94" y="72" width="62" height="22"/><rect x="178" y="44" width="62" height="22"/></g></svg>
) : k === "diagram" ? (
  <svg viewBox="0 0 260 110"><g fill="none" stroke="currentColor" opacity=".35"><rect x="2" y="4" width="256" height="34"/><rect x="2" y="40" width="256" height="34"/><rect x="2" y="76" width="256" height="30"/></g>
    <g fill="none" stroke="currentColor" opacity=".6"><rect x="34" y="12" width="44" height="18" rx="4"/><rect x="112" y="48" width="44" height="18" rx="4"/><rect x="190" y="82" width="44" height="18" rx="4"/><circle cx="18" cy="21" r="6"/><path d="M168 57l8-8 8 8-8 8z"/><path d="M24 21h10M78 21h16v36h18M156 57h12M184 57h6v34"/></g></svg>
) : (
  <svg viewBox="0 0 260 110"><g fill="none" stroke="currentColor" opacity=".6"><rect x="20" y="40" width="60" height="30"/><rect x="100" y="40" width="60" height="30"/><rect x="180" y="40" width="60" height="30"/><path d="M80 55h20M160 55h20"/></g></svg>
);

const STARTER = {
  stages: [
    { key: "submit", name: "Submit", kind: "primary", steps: [{ key: "submit-request", name: "Submit request", kind: "task" }] },
    { key: "review", name: "Review", kind: "primary", sla: "P5D", steps: [{ key: "approve", name: "Approve request", kind: "approval", onReject: "end" }] },
    { key: "resolved", name: "Resolved", kind: "resolution", steps: [] },
  ],
};

export default function Studio() {
  const r = useRouter();
  const { data, error } = useLoad(async () => {
    const ps = await api.get<ProcessDef[]>("/api/processes");
    return Promise.all((ps ?? []).map(async (p) => ({ p, v: ((await api.get<Version[]>(`/api/processes/${p.key}/versions`)) ?? [])[0] })));
  });
  // key and prefix follow the name until the designer edits them
  const [n, setN] = useState<{ key: string; name: string; prefix: string; keySet?: boolean; prefixSet?: boolean; type: FlowType; bpmn?: string; file?: string } | null>(null);
  // names in any language: when nothing latin is left, fall back to a neutral key / prefix
  const [rnd] = useState(() => Math.random().toString(36).slice(2, 6));
  const slug = (x: string) => x.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || (x.trim() ? `app-${rnd}` : "");
  const prefixOf = (x: string) => (x.toUpperCase().split(/[^A-Z0-9]+/).find(Boolean) ?? (x.trim() ? "CASE" : "")).slice(0, 12);
  const [e, setE] = useState<string>();
  const create = async () => {
    if (!n) return;
    try {
      const type: FlowType = n.bpmn ? "diagram" : n.type;
      await api.post("/api/processes", { key: n.key, name: n.name, numberPrefix: n.prefix || undefined, flowType: type });
      const res = await api.post<{ version: Version }>(`/api/processes/${n.key}/versions`, { bpmn: type === "diagram" ? n.bpmn ?? DIAGRAM : BLANK });
      if (type !== "diagram") await api.put(`/api/versions/${res.version.id}/lifecycle`, type === "simple" ? SIMPLE : STARTER);
      r.push(`/studio/${n.key}/${res.version.id}/${type === "diagram" ? "flow" : "lifecycle"}`);
    } catch (x: any) { setE(x.message); }
  };
  return (
    <Page title={t("App Studio")} actions={<button className="btn" onClick={() => setN({ key: "", name: "", prefix: "", type: "stages" })}>{t("New app")}</button>}>
      <Err e={error ?? e} />
      {n && (
        <div className="card">
          <div className="new-app">
            <Field label={t("Name")}><input autoFocus value={n.name} onChange={(x) => setN({ ...n, name: x.target.value,
              key: n.keySet ? n.key : slug(x.target.value), prefix: n.prefixSet ? n.prefix : prefixOf(x.target.value) })} /></Field>
            <Field label={t("Key (lowercase)")}><input className="mono" value={n.key} onChange={(x) => setN({ ...n, key: x.target.value.toLowerCase(), keySet: true })} /></Field>
            <Field label={t("Case number prefix")}><input className="mono" maxLength={12} value={n.prefix}
              onChange={(x) => setN({ ...n, prefix: x.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ""), prefixSet: true })} /></Field>
          </div>
          <h3 className="mt">{t("How should the work flow?")}</h3>
          <div className="flow-types">
            {TYPES.map((x) => (
              <button key={x.k} type="button" className={"flow-type" + (n.type === x.k && !n.bpmn ? " on" : "")} onClick={() => setN({ ...n, type: x.k, bpmn: undefined, file: undefined })}>
                <span className="flow-prev"><Preview k={x.k} /></span>
                <span className="flow-tx"><b>{t(x.name)}</b><span>{t(x.text)}</span><ul>{x.best.map((b) => <li key={b}>{t(b)}</li>)}</ul></span>
              </button>
            ))}
          </div>
          <div className="mt">
            <DropZone accept=".bpmn,.xml" label={n.file ? `${t("BPMN file")}: ${n.file}` : t("Or import a BPMN file (opens as a diagram)")}
              onFiles={async (fs) => { const x = await fs[0].text(); if (!x.includes("definitions")) { setE(t("This is not a BPMN file")); return; } setE(undefined); setN({ ...n, type: "diagram", bpmn: x, file: fs[0].name }); }} />
          </div>
          <div className="bar"><button className="btn" disabled={!n.key || !n.name} onClick={create}>{t("Create")}</button><button className="link" onClick={() => setN(null)}>{t("Cancel")}</button></div>
        </div>
      )}
      <div className="tbl-wrap"><table className="tbl tbl-apps">
        <thead><tr><th>{t("App")}</th><th>{t("Key")}</th><th>{t("Case number prefix")}</th><th>{t("Latest version")}</th><th>{t("Status")}</th><th>{t("Fiscal year")}</th></tr></thead>
        <tbody>{(data ?? []).map(({ p, v }) => (
          <tr key={p.key}>
            <td>{v ? <Link href={`/studio/${p.key}/${v.id}/lifecycle`}>{p.name}</Link> : p.name}</td>
            <td className="mono small">{p.key}</td><td className="mono small">{p.numberPrefix || p.key.toUpperCase()}</td><td>{v ? `v${v.no}` : "-"}</td><td>{v && <Status s={v.status} />}</td><td>{v?.fiscalYear ?? "-"}</td>
          </tr>
        ))}</tbody>
      </table></div>
    </Page>
  );
}
