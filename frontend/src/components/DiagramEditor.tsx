"use client";
// The Diagram designer: a BPMN 2.0 canvas with the system's own palette,
// tools, zoom, minimap and a step panel (who does it, screen, outcomes, time,
// when it runs). The drawing is the cards renderer (rfRenderer); everything
// is saved as BPMN 2.0 plus the step settings (bindings).
import { useEffect, useMemo, useRef, useState } from "react";
import Link from "@/components/TLink";
import Dropdown from "@/components/Dropdown";
import { api, Binding, Form, Queue, Step, Version } from "@/lib/api";
import { durOpts } from "@/lib/format";
import { t } from "@/lib/i18n";
import { EMPTY } from "./Bpmn";
import "bpmn-js/dist/assets/diagram-js.css";
import "bpmn-js/dist/assets/bpmn-js.css";
import "bpmn-js/dist/assets/bpmn-font/css/bpmn-embedded.css";
import "diagram-js-minimap/assets/diagram-js-minimap.css";

const TIME = durOpts(["PT4H", "PT8H", "P1D", "P2D", "P3D", "P5D", "P7D", "P14D", "P30D"]);
const HUMAN = ["bpmn:UserTask", "bpmn:ManualTask"];
const KIND: Record<string, string> = {
  "bpmn:StartEvent": "Start", "bpmn:EndEvent": "End", "bpmn:UserTask": "Task", "bpmn:ManualTask": "Manual task",
  "bpmn:ServiceTask": "Automation", "bpmn:BusinessRuleTask": "Rule", "bpmn:SendTask": "Send message", "bpmn:ReceiveTask": "Wait for a message",
  "bpmn:ExclusiveGateway": "Decision", "bpmn:ParallelGateway": "Split / join", "bpmn:InclusiveGateway": "Decision (many)",
  "bpmn:IntermediateCatchEvent": "Wait", "bpmn:CallActivity": "Sub-case", "bpmn:SubProcess": "Sub-process", "bpmn:Participant": "Lane group",
  "bpmn:Lane": "Lane", "bpmn:SequenceFlow": "Outcome", "bpmn:Task": "Step",
};

type Pal = { k: string; label: string; type: string; ev?: string; svg: React.ReactNode };
const s = { fill: "none", stroke: "currentColor", strokeWidth: 1.6 } as const;
const PALETTE: (Pal | "-")[] = [
  { k: "start", label: "Start", type: "bpmn:StartEvent", svg: <circle cx="10" cy="10" r="7" {...s} /> },
  { k: "task", label: "Task for a person", type: "bpmn:UserTask", svg: <><rect x="2" y="5" width="16" height="11" {...s} /><circle cx="10" cy="9" r="1.8" {...s} strokeWidth={1.2} /></> },
  { k: "auto", label: "Automation", type: "bpmn:ServiceTask", svg: <><rect x="2" y="5" width="16" height="11" {...s} /><path d="M8 8l-2 2.5L8 13M12 8l2 2.5L12 13" {...s} strokeWidth={1.2} /></> },
  { k: "rule", label: "Rule", type: "bpmn:BusinessRuleTask", svg: <><rect x="2" y="5" width="16" height="11" {...s} /><path d="M2 9h16M7 9v7" {...s} strokeWidth={1.2} /></> },
  { k: "send", label: "Send message", type: "bpmn:SendTask", svg: <><rect x="3" y="5" width="14" height="10" {...s} /><path d="M3 6l7 5 7-5" {...s} strokeWidth={1.2} /></> },
  { k: "xor", label: "Decision", type: "bpmn:ExclusiveGateway", svg: <path d="M10 2l8 8-8 8-8-8z" {...s} /> },
  { k: "and", label: "Split / join", type: "bpmn:ParallelGateway", svg: <><path d="M10 2l8 8-8 8-8-8z" {...s} /><path d="M10 6v8M6 10h8" {...s} strokeWidth={1.2} /></> },
  { k: "timer", label: "Wait (timer)", type: "bpmn:IntermediateCatchEvent", ev: "bpmn:TimerEventDefinition", svg: <><circle cx="10" cy="10" r="7" {...s} /><path d="M10 6v4l3 2" {...s} strokeWidth={1.2} /></> },
  { k: "call", label: "Sub-case", type: "bpmn:CallActivity", svg: <><rect x="2" y="5" width="16" height="11" {...s} /><path d="M8 13h4M10 11v4" {...s} strokeWidth={1.2} /></> },
  "-",
  { k: "lane", label: "Lanes", type: "bpmn:Participant", svg: <><rect x="2" y="3" width="16" height="14" {...s} /><path d="M6 3v14M6 10h12" {...s} strokeWidth={1.2} /></> },
  { k: "end", label: "End", type: "bpmn:EndEvent", svg: <circle cx="10" cy="10" r="6.5" {...s} strokeWidth={3} /> },
];

type El = { id: string; type: string; businessObject: any; incoming: El[]; outgoing: El[]; source?: El; target?: El; x: number; y: number; width: number; height: number };

/** Problems that would stop the flow from running, in plain words. */
function lint(els: El[]): { id: string; msg: string }[] {
  const out: { id: string; msg: string }[] = [];
  const nodes = els.filter((e) => !["bpmn:SequenceFlow", "bpmn:Participant", "bpmn:Lane", "bpmn:Process", "label", "bpmn:Collaboration"].includes(e.type) && e.businessObject && !e.type.startsWith("bpmn:Text") && e.type !== "bpmn:Association");
  if (!nodes.some((n) => n.type === "bpmn:StartEvent")) out.push({ id: "", msg: t("No start") });
  if (!nodes.some((n) => n.type === "bpmn:EndEvent")) out.push({ id: "", msg: t("No end") });
  for (const n of nodes) {
    const name = n.businessObject.name || KIND[n.type] || n.type;
    const inc = (n.incoming ?? []).filter((c) => c.type === "bpmn:SequenceFlow").length;
    const outg = (n.outgoing ?? []).filter((c) => c.type === "bpmn:SequenceFlow").length;
    if (n.type !== "bpmn:StartEvent" && n.type !== "bpmn:BoundaryEvent" && !inc) out.push({ id: n.id, msg: `${name}: ${t("nothing leads here")}` });
    if (n.type !== "bpmn:EndEvent" && !outg) out.push({ id: n.id, msg: `${name}: ${t("no way out")}` });
    if (n.type === "bpmn:ExclusiveGateway" && outg === 1 && inc === 1) out.push({ id: n.id, msg: `${name}: ${t("a decision needs two or more outcomes")}` });
    if (!n.businessObject.name && n.type.endsWith("Task")) out.push({ id: n.id, msg: `${KIND[n.type] ?? n.type}: ${t("no name")}` });
  }
  return out;
}

export default function DiagramEditor({ v, onSaved }: { v: Version; onSaved: (v: Version) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const mod = useRef<any>(null);
  const [rev, setRev] = useState(0); // bumps on every change of the diagram
  const [sel, setSel] = useState<El>();
  const [tool, setTool] = useState<"select" | "connect" | "hand">("select");
  const [can, setCan] = useState({ undo: false, redo: false });
  const [zoom, setZoom] = useState(1);
  const [dirty, setDirty] = useState(false);
  const [menu, setMenu] = useState(false);
  const [showProblems, setShowProblems] = useState(false);
  const [msg, setMsg] = useState<string>();
  const [e, setE] = useState<string>();
  const [fy, setFy] = useState(v.fiscalYear ? String(v.fiscalYear) : "");
  const [binds, setBinds] = useState<Record<string, Binding>>({});
  const [forms, setForms] = useState<Form[]>([]);
  const [roles, setRoles] = useState<string[]>([]);
  const [queues, setQueues] = useState<Queue[]>([]);

  useEffect(() => {
    api.get<Step[]>(`/api/versions/${v.id}/steps`).then((st) => setBinds(Object.fromEntries((st ?? []).map((x) => [x.nodeId, { ...x.binding, nodeId: x.nodeId }])))).catch(() => undefined);
    api.get<Form[]>("/api/forms").then((x) => setForms(x ?? [])).catch(() => undefined);
    api.get<string[]>("/api/role-names").then((x) => setRoles(x ?? [])).catch(() => undefined);
    api.get<Queue[]>("/api/queues").then((x) => setQueues(x ?? [])).catch(() => undefined);
  }, [v.id]);

  useEffect(() => {
    let dead = false;
    (async () => {
      const Mod = (await import("bpmn-js/lib/Modeler")).default;
      const { rfRendererModule } = await import("./rfRenderer");
      const minimap = (await import("diagram-js-minimap")).default;
      if (dead || !box.current) return;
      const m = new Mod({ container: box.current, additionalModules: [rfRendererModule, minimap] });
      mod.current = m;
      await m.importXML(v.bpmn || EMPTY);
      const canvas = m.get("canvas") as any;
      // fit, but never so small the names cannot be read: then start at the left
      canvas.zoom("fit-viewport", "auto");
      if (canvas.zoom() > 1) canvas.zoom(1, "auto");
      if (canvas.zoom() < 0.8) { const bb = canvas.getActiveLayer().getBBox(); canvas.zoom(0.8); const vb = canvas.viewbox(); canvas.viewbox({ x: bb.x - 40, y: bb.y + bb.height / 2 - vb.height / 2, width: vb.width, height: vb.height }); }
      setZoom(canvas.zoom());
      (m.get("minimap") as any).open();
      const bus = m.get("eventBus") as any;
      bus.on("selection.changed", (x: any) => setSel(x.newSelection?.length === 1 ? x.newSelection[0] : undefined));
      bus.on("commandStack.changed", () => {
        const cs = m.get("commandStack") as any;
        setCan({ undo: cs.canUndo(), redo: cs.canRedo() });
        setDirty(true); setRev((r) => r + 1);
      });
      bus.on("canvas.viewbox.changed", () => setZoom(canvas.zoom()));
      bus.on(["hand.ended", "hand.canceled", "global-connect.ended", "global-connect.canceled"], () => setTool("select"));
      setRev((r) => r + 1);
    })();
    return () => { dead = true; mod.current?.destroy(); mod.current = null; };
  }, [v.id, v.bpmn]);

  const get = (k: string) => mod.current?.get(k);
  const elements: El[] = useMemo(() => (mod.current ? get("elementRegistry").getAll() : []), [rev]); // eslint-disable-line react-hooks/exhaustive-deps
  const problems = useMemo(() => lint(elements), [elements]);
  const nodes = elements.filter((x) => x.businessObject && !["bpmn:SequenceFlow", "bpmn:Participant", "bpmn:Lane", "bpmn:Process", "bpmn:Collaboration", "label"].includes(x.type) && !x.type.startsWith("bpmn:Text") && x.type !== "bpmn:Association");
  const humans = nodes.filter((x) => HUMAN.includes(x.type));
  const cur = sel ? (get("elementRegistry")?.get(sel.id) as El | undefined) : undefined;

  const create = (p: Pal, ev: React.MouseEvent | React.DragEvent) => {
    const ef = get("elementFactory");
    const shape = p.type === "bpmn:Participant" ? ef.createParticipantShape() : ef.createShape({ type: p.type, ...(p.ev ? { eventDefinitionType: p.ev } : {}) });
    get("create").start(ev.nativeEvent, shape);
  };
  const pickTool = (k: typeof tool, ev: React.MouseEvent) => {
    if (k === "hand") get("handTool").activateHand(ev.nativeEvent, true);
    if (k === "connect") get("globalConnect").start(ev.nativeEvent, true);
    if (k === "select") { get("handTool").isActive() && get("handTool").toggle(); get("globalConnect").isActive?.() && get("globalConnect").toggle(); }
    setTool(k);
  };
  const doZoom = (z: number | "fit") => {
    const c = get("canvas");
    if (z === "fit") c.zoom("fit-viewport", "auto"); else c.zoom(Math.min(4, Math.max(0.2, z)), "auto");
  };
  const autoLayout = async () => {
    setE(undefined);
    try {
      const { layoutProcess } = await import("bpmn-auto-layout");
      const { xml } = await mod.current.saveXML();
      if (xml.includes("<bpmn:participant") || xml.includes("<participant")) { setE(t("Auto layout works on flows without lanes.")); return; }
      const out = await layoutProcess(xml);
      await mod.current.importXML(out);
      get("canvas").zoom("fit-viewport", "auto");
      setDirty(true); setRev((r) => r + 1);
    } catch (x) { setE((x as Error).message); }
  };
  const fileName = `${v.processKey}-v${v.no}`;
  const download = (blob: Blob, name: string) => { const a = document.createElement("a"); a.href = URL.createObjectURL(blob); a.download = name; a.click(); };
  const exportAs = async (k: "bpmn" | "svg" | "png") => {
    setMenu(false);
    if (k === "bpmn") { const { xml } = await mod.current.saveXML({ format: true }); return download(new Blob([xml], { type: "application/xml" }), `${fileName}.bpmn`); }
    const { svg } = await mod.current.saveSVG();
    // theme variables do not exist outside the page: resolve them first
    const cs = getComputedStyle(box.current!);
    const flat = svg.replace(/var\((--[\w-]+)(?:,\s*([^)]+))?\)/g, (_: string, n: string, d?: string) => cs.getPropertyValue(n).trim() || d || "#161616");
    if (k === "svg") return download(new Blob([flat], { type: "image/svg+xml" }), `${fileName}.svg`);
    const img = new Image();
    img.onload = () => {
      const c = document.createElement("canvas"); c.width = img.width * 2; c.height = img.height * 2;
      const g = c.getContext("2d")!; g.fillStyle = cs.getPropertyValue("--cds-layer-01").trim() || "#fff"; g.fillRect(0, 0, c.width, c.height);
      g.scale(2, 2); g.drawImage(img, 0, 0);
      c.toBlob((b) => b && download(b, `${fileName}.png`));
    };
    img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(flat);
  };
  const save = async () => {
    setE(undefined); setMsg(undefined);
    try {
      const { xml } = await mod.current.saveXML({ format: true });
      const r = await api.put<{ version: Version; warnings: string[] }>(`/api/versions/${v.id}`, { bpmn: xml, fiscalYear: fy ? Number(fy) : 0 });
      const steps = await api.get<Step[]>(`/api/versions/${v.id}/steps`);
      await api.put(`/api/versions/${v.id}/bindings`, (steps ?? []).map((x) => ({ ...x.binding, ...(binds[x.nodeId] ?? {}), nodeId: x.nodeId })));
      setDirty(false);
      setMsg(r.warnings?.length ? r.warnings.join(" · ") : t("Saved"));
      onSaved(r.version);
    } catch (x) { setE((x as Error).message); }
  };
  const focus = (id: string) => {
    const el = get("elementRegistry").get(id);
    if (!el) return;
    get("selection").select(el);
    get("canvas").scrollToElement(el);
  };

  // step settings
  const b: Binding = (cur && binds[cur.id]) || { nodeId: cur?.id ?? "", ui: "form" };
  const setB = (p: Partial<Binding>) => { if (!cur) return; setBinds((x) => ({ ...x, [cur.id]: { ...b, ...p, nodeId: cur.id } })); setDirty(true); };
  const route = (b.route ?? {}) as NonNullable<Binding["route"]>;
  const setR = (p: Partial<NonNullable<Binding["route"]>>) => setB({ route: { ...route, ...p } });
  const who = route.mode === "related" ? "related" : !route.mode || route.mode === "role" ? "role" : "rules";
  const rename = (el: El, name: string) => { get("modeling").updateLabel(el, name); };
  const related = [
    { value: "requester", label: t("The requester") },
    ...humans.filter((h) => h.id !== cur?.id).map((h) => ({ value: `step:${h.id}`, label: `${t("Who did")} ${h.businessObject.name || h.id}` })),
  ];

  return (
    <div className="dg">
      <nav className="dg-pal" aria-label={t("Elements")}>
        {PALETTE.map((p, i) => p === "-" ? <hr key={i} /> : (
          <button key={p.k} title={t(p.label)} aria-label={t(p.label)} draggable onDragStart={(ev) => { ev.preventDefault(); create(p, ev); }} onClick={(ev) => create(p, ev)}>
            <svg width="20" height="20" viewBox="0 0 20 20">{p.svg}</svg>
          </button>
        ))}
      </nav>
      <div className="dg-main">
        <div className="dg-tool">
          <span className="seg">
            {(["select", "connect", "hand"] as const).map((k) => <button key={k} className={tool === k ? "on" : ""} onClick={(ev) => pickTool(k, ev)}>{t(k === "select" ? "Select" : k === "connect" ? "Connect" : "Hand")}</button>)}
          </span>
          <span className="seg">
            <button disabled={!can.undo} onClick={() => get("commandStack").undo()}>{t("Undo")}</button>
            <button disabled={!can.redo} onClick={() => get("commandStack").redo()}>{t("Redo")}</button>
          </span>
          <button className="btn-o sm" onClick={autoLayout}>{t("Auto layout")}</button>
          <span className="sp" />
          <button className={"dg-valid" + (problems.length ? " bad" : "")} onClick={() => setShowProblems(!showProblems)}>
            <i />{problems.length ? `${problems.length} ${t(problems.length === 1 ? "problem" : "problems")}` : t("Valid BPMN")}
          </button>
          <span className="dg-menu-w">
            <button className="btn-o sm" onClick={() => setMenu(!menu)} aria-expanded={menu}>{t("Export")} ▾</button>
            {menu && <div className="dg-menu">
              <button onClick={() => exportAs("bpmn")}>BPMN 2.0 (.bpmn)<small>{t("other tools")}</small></button>
              <button onClick={() => exportAs("svg")}>{t("SVG image")}</button>
              <button onClick={() => exportAs("png")}>{t("PNG image")}</button>
            </div>}
          </span>
          <button className="btn sm" onClick={save} disabled={!dirty}>{t("Save")}</button>
        </div>
        {(e || msg) && <div className={e ? "err dg-note" : "ok dg-note"}>{e ?? msg}</div>}
        {showProblems && problems.length > 0 && (
          <ul className="dg-problems">{problems.map((p, i) => <li key={i}>{p.id ? <button className="link" onClick={() => focus(p.id)}>{p.msg}</button> : p.msg}</li>)}</ul>
        )}
        <div className="dg-canvas bpmn-rf" ref={box} />
        <div className="dg-zoom">
          <button onClick={() => doZoom(zoom - 0.1)} aria-label={t("Zoom out")}>−</button>
          <button onClick={() => doZoom(1)}>{Math.round(zoom * 100)}%</button>
          <button onClick={() => doZoom(zoom + 0.1)} aria-label={t("Zoom in")}>+</button>
          <button onClick={() => doZoom("fit")} aria-label={t("Fit")}>⤢</button>
        </div>
      </div>

      <aside className="dg-side">
        {!cur || cur.type === "bpmn:Process" || cur.type === "bpmn:Collaboration" ? (
          <>
            <div className="dg-sh"><h3>{t("Flow")}</h3><span className="sp" /><span className="muted small">BPMN 2.0</span></div>
            <div className="dg-sec"><h4>{t("STEPS")}</h4>
              {nodes.filter((n) => n.type.endsWith("Task") || n.type === "bpmn:CallActivity").map((n) => (
                <button key={n.id} className="dg-row" onClick={() => focus(n.id)}><span>{n.businessObject.name || n.id}</span><small>{t(KIND[n.type] ?? n.type)}</small></button>
              ))}
            </div>
            <div className="dg-sec"><h4>{t("VERSION")}</h4>
              <div className="lbl">{t("Fiscal year")}</div>
              <input className="dg-in" inputMode="numeric" value={fy} onChange={(x) => { setFy(x.target.value); setDirty(true); }} />
            </div>
          </>
        ) : (
          <>
            <div className="dg-sh">
              <input className="dg-name" value={cur.businessObject.name ?? ""} placeholder={t("Name")} onChange={(x) => rename(cur, x.target.value)} />
              <span className="muted small">{t(KIND[cur.type] ?? cur.type.replace("bpmn:", ""))}</span>
            </div>

            {HUMAN.includes(cur.type) && <>
              <div className="dg-sec"><h4>{t("WHO DOES IT")}</h4>
                <div className="dg-radios">
                  {([["role", "A role", "Anyone with the role picks it up"], ["related", "Someone related to the case", "The requester, someone on their profile, or who did an earlier step"], ["rules", "By rules", "A work queue and how work is shared"]] as const).map(([k, l, d]) => (
                    <button key={k} className={who === k ? "on" : ""} onClick={() => setR({ mode: k === "role" ? "role" : k === "related" ? "related" : route.mode && !["role", "related"].includes(route.mode) ? route.mode : "queue" })}>
                      <span className="rb" /><span>{t(l)}<small>{t(d)}</small></span>
                    </button>
                  ))}
                </div>
                {who === "role" && <><div className="lbl">{t("Role")}</div><Dropdown options={roles.map((r) => ({ value: r, label: r }))} value={b.role} onChange={(x) => setB({ role: x })} allowCustom /></>}
                {who === "related" && <><div className="lbl">{t("Person")}</div><Dropdown options={related} value={route.related} onChange={(x) => setR({ related: x })} allowCustom placeholder="requester.manager" /></>}
                {who === "rules" && <>
                  <div className="lbl">{t("Share work by")}</div>
                  <Dropdown options={[{ value: "queue", label: t("Work queue") }, { value: "workload", label: t("Least busy member") }, { value: "roundrobin", label: t("Round robin") }, { value: "skill", label: t("Member with skill") }, { value: "user", label: t("Specific user") }, { value: "expression", label: t("Expression") }]} value={route.mode} onChange={(x) => setR({ mode: x })} />
                  {["queue", "workload", "roundrobin", "skill"].includes(route.mode ?? "") && <><div className="lbl">{t("Queue")}</div><Dropdown options={queues.map((q) => ({ value: q.key, label: q.name }))} value={route.queue} onChange={(x) => setR({ queue: x })} /></>}
                  {route.mode === "skill" && <><div className="lbl">{t("Skill")}</div><input className="dg-in" value={route.skill ?? ""} onChange={(x) => setR({ skill: x.target.value })} /></>}
                  {route.mode === "user" && <><div className="lbl">{t("User")}</div><input className="dg-in mono" value={route.user ?? ""} onChange={(x) => setR({ user: x.target.value })} /></>}
                  {route.mode === "expression" && <><div className="lbl">{t("Expression")}</div><input className="dg-in mono" value={route.expr ?? ""} onChange={(x) => setR({ expr: x.target.value })} /></>}
                </>}
                {who !== "role" && <>
                  <div className="lbl">{t("If nobody is found, send to")}</div>
                  <Dropdown options={[...queues.map((q) => ({ value: "q:" + q.key, label: q.name })), ...roles.map((r) => ({ value: "r:" + r, label: `${t("Role")} ${r}` }))]}
                    value={route.fallbackQueue ? "q:" + route.fallbackQueue : route.fallbackRole ? "r:" + route.fallbackRole : undefined}
                    onChange={(x: string) => setR({ fallbackQueue: x.startsWith("q:") ? x.slice(2) : undefined, fallbackRole: x.startsWith("r:") ? x.slice(2) : undefined })} placeholder={t("Nobody")} />
                </>}
                <div className="lbl">{t("Not given to")}</div>
                <Dropdown multiple options={[{ value: "requester", label: t("The requester") }, { value: "previous", label: t("Anyone who did an earlier step") }]} value={route.notSame ?? []} onChange={(x) => setR({ notSame: x })} placeholder={t("No limit")} />
              </div>

              <div className="dg-sec"><h4>{t("SCREEN")}</h4>
                <Dropdown options={forms.map((f) => ({ value: f.key, label: f.name }))} value={b.formKey} onChange={(x) => setB({ ui: "form", formKey: x })} placeholder={t("No form")} />
                {b.formKey && <div className="small" style={{ marginTop: 6 }}><Link href={`/designer/forms/${b.formKey}`}>{t("Open in form builder")}</Link></div>}
              </div>

              <div className="dg-sec"><h4>{t("TIME")}</h4>
                <div className="dg-2">
                  <div><div className="lbl">{t("Goal")}</div><Dropdown options={TIME} value={b.goal} onChange={(x) => setB({ goal: x })} allowCustom placeholder={t("None")} /></div>
                  <div><div className="lbl">{t("Deadline")}</div><Dropdown options={TIME} value={b.sla} onChange={(x) => setB({ sla: x })} allowCustom placeholder={t("None")} /></div>
                </div>
              </div>
            </>}

            {cur.type !== "bpmn:SequenceFlow" && cur.type !== "bpmn:EndEvent" && (
              <div className="dg-sec"><h4>{t("OUTCOMES")}</h4>
                {(cur.outgoing ?? []).filter((c) => c.type === "bpmn:SequenceFlow").map((c) => (
                  <div key={c.id} className="dg-out">
                    <input className="dg-in" value={c.businessObject.name ?? ""} placeholder={t("Outcome name")} onChange={(x) => rename(c, x.target.value)} />
                    <Dropdown options={nodes.filter((n) => n.id !== cur.id).map((n) => ({ value: n.id, label: n.businessObject.name || t(KIND[n.type] ?? n.type) }))} value={c.target?.id}
                      onChange={(x: string) => { const tg = get("elementRegistry").get(x); if (tg) get("modeling").reconnectEnd(c, tg, { x: tg.x + tg.width / 2, y: tg.y + tg.height / 2 }); }} />
                  </div>
                ))}
                <Dropdown options={nodes.filter((n) => n.id !== cur.id).map((n) => ({ value: n.id, label: n.businessObject.name || t(KIND[n.type] ?? n.type) }))} value={undefined}
                  onChange={(x: string) => { const tg = get("elementRegistry").get(x); if (tg) get("modeling").connect(cur, tg); }} placeholder={t("+ Outcome to…")} />
              </div>
            )}

            {cur.type === "bpmn:SequenceFlow" && (
              <div className="dg-sec"><h4>{t("TAKEN WHEN")}</h4>
                <input className="dg-in mono" value={cur.businessObject.conditionExpression?.body ?? ""} placeholder="amount > 500000"
                  onChange={(x) => {
                    const moddle = get("moddle");
                    get("modeling").updateProperties(cur, { conditionExpression: x.target.value ? moddle.create("bpmn:FormalExpression", { body: x.target.value }) : undefined });
                  }} />
              </div>
            )}

            {HUMAN.includes(cur.type) && (
              <div className="dg-sec"><h4>{t("RUN THIS STEP")}</h4>
                <div className="dg-radios">
                  <button className={b.condition ? "" : "on"} onClick={() => setB({ condition: "" })}><span className="rb" /><span>{t("Always")}</span></button>
                  <button className={b.condition !== undefined && b.condition !== "" ? "on" : ""} onClick={() => setB({ condition: b.condition || " " })}><span className="rb" /><span>{t("Only when…")}</span></button>
                </div>
                {b.condition ? <><div className="lbl">{t("Condition")}</div><input className="dg-in mono" value={b.condition.trim()} placeholder="days > 5" onChange={(x) => setB({ condition: x.target.value || " " })} /></> : null}
              </div>
            )}
          </>
        )}
      </aside>
    </div>
  );
}
