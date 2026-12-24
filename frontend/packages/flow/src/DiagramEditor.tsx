"use client";
// The Diagram designer: a BPMN 2.0 canvas with the system's own palette,
// tools, zoom, minimap and a step panel (who does it, screen, outcomes, time,
// when it runs). The drawing is the cards renderer (rfRenderer); everything
// is saved as BPMN 2.0 plus the step settings (bindings).
import { useEffect, useMemo, useRef, useState } from "react";
import Link from "@lowcode/core/nav";
import Dropdown from "@lowcode/ui/Dropdown";
import type { Form, Named } from "@lowcode/core/types";
import type { Binding, Drawing, Panel } from "./types";
import { host, NotConnected } from "@lowcode/core/host";
import { amountFields, peopleFields, rowFields } from "@lowcode/core/datafields";
import { condOf as lineCond, decides, isChoice, openLines, tidyFlow } from "./flowxml";
import { t } from "@lowcode/core/i18n";
import { EMPTY } from "./Bpmn";
import { Problem, problemText, whyText } from "@lowcode/core/problems";
import { drawingsOf, useAskedStep } from "./sources";
import DurPicker from "@lowcode/ui/DurPicker";
import NotSame from "./NotSame";
import { useDialog } from "@lowcode/ui/useDialog";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { CondPicker, PickField, pickFields } from "@lowcode/ui/Pickers";
import GroupStep, { readPanel } from "./GroupStep";
import "bpmn-js/dist/assets/diagram-js.css";
import "bpmn-js/dist/assets/bpmn-js.css";
import "bpmn-js/dist/assets/bpmn-font/css/bpmn-embedded.css";
import "diagram-js-minimap/assets/diagram-js-minimap.css";

const TIME = ["PT4H", "PT8H", "P1D", "P2D", "P3D", "P5D", "P7D", "P14D", "P30D"];
// the system's own step settings, so their namespace is always written
const CM = { cm: { name: "cm", uri: "http://enterprisex.io/schema/cm/1.0", prefix: "cm", types: [] } };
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

// what the drawing shows wrong by itself; the server names the rest
const SEEN = ["flow", "no-otherwise"];
const NOT_NODES = ["bpmn:SequenceFlow", "bpmn:Participant", "bpmn:Lane", "bpmn:Process", "bpmn:Collaboration", "label", "bpmn:Association"];

/** Problems that would stop the flow from running, in plain words. */
function lint(els: El[]): { id: string; msg: string }[] {
  const out: { id: string; msg: string }[] = [];
  const nodes = els.filter((e) => !NOT_NODES.includes(e.type) && e.businessObject && !e.type.startsWith("bpmn:Text"));
  if (!nodes.some((n) => n.type === "bpmn:StartEvent")) out.push({ id: "", msg: t("No start") });
  if (!nodes.some((n) => n.type === "bpmn:EndEvent")) out.push({ id: "", msg: t("No end") });
  for (const n of nodes) {
    const name = n.businessObject.name || t(KIND[n.type] ?? n.type);
    const inc = (n.incoming ?? []).filter((c) => c.type === "bpmn:SequenceFlow").length;
    const outg = (n.outgoing ?? []).filter((c) => c.type === "bpmn:SequenceFlow").length;
    if (n.type !== "bpmn:StartEvent" && n.type !== "bpmn:BoundaryEvent" && !inc) out.push({ id: n.id, msg: `${name}: ${t("nothing leads here")}` });
    if (n.type !== "bpmn:EndEvent" && !outg) out.push({ id: n.id, msg: `${name}: ${t("no way out")}` });
    if (n.type === "bpmn:ExclusiveGateway" && outg === 1 && inc === 1) out.push({ id: n.id, msg: `${name}: ${t("a decision needs two or more outcomes")}` });
    if (isChoice(n.businessObject)) {
      const open = openLines(n.businessObject).length;
      if (!open) out.push({ id: n.id, msg: `${name}: ${t("say where the case goes when no condition fits")}` });
      if (open > 1 && n.type === "bpmn:ExclusiveGateway") out.push({ id: n.id, msg: `${name}: ${t("only one outcome can be for every other case")}` });
    }
    if (!n.businessObject.name && n.type.endsWith("Task")) out.push({ id: n.id, msg: `${t(KIND[n.type] ?? n.type)}: ${t("no name")}` });
  }
  return out;
}

export default function DiagramEditor<V extends Drawing>({ v, onSaved }: { v: V; onSaved: (v: V) => void }) {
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
  const [queues, setQueues] = useState<Named[]>([]);
  const [procs, setProcs] = useState<Named[]>([]);
  const [found, setFound] = useState<Problem[]>([]); // what the server finds in the saved flow
  const loadFound = () => Promise.resolve(drawingsOf()?.problems?.(v.id) ?? []).then((x) => setFound((x ?? []).filter((p) => !SEEN.includes(p.code)))).catch(() => setFound([]));
  const dlg = useDialog();
  const unsaved = useUnsaved(dirty);

  useEffect(() => {
    Promise.resolve(drawingsOf()?.steps(v.id) ?? []).then((st) => setBinds(Object.fromEntries((st ?? []).map((x) => [x.nodeId, { ...x.binding, nodeId: x.nodeId }])))).catch(() => undefined);
    Promise.resolve(host().forms?.() ?? []).then((x) => setForms(x ?? [])).catch(() => undefined);
    Promise.resolve(host().roles?.() ?? []).then((x) => setRoles(x ?? [])).catch(() => undefined);
    Promise.resolve(host().queues?.() ?? []).then((x) => setQueues(x ?? [])).catch(() => undefined);
    Promise.resolve(host().processes?.() ?? []).then((x) => setProcs(x ?? [])).catch(() => undefined);
    loadFound();
  }, [v.id]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    let dead = false;
    (async () => {
      const Mod = (await import("bpmn-js/lib/Modeler")).default;
      const { rfRendererModule } = await import("./rfRenderer");
      const minimap = (await import("diagram-js-minimap")).default;
      if (dead || !box.current) return;
      const m = new Mod({ container: box.current, additionalModules: [rfRendererModule, minimap], moddleExtensions: CM });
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
  const problems = useMemo(() => [...lint(elements), ...found.map((p) => ({ id: p.node ?? "", msg: problemText(p) }))], [elements, found]);
  const nodes = elements.filter((x) => x.businessObject && !NOT_NODES.includes(x.type) && !x.type.startsWith("bpmn:Text"));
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
  const xmlNow = async (): Promise<string> => {
    tidyFlow(nodes.map((n) => n.businessObject), Object.values(binds).map((x) => x.condition));
    return (await mod.current.saveXML({ format: true })).xml;
  };
  const fileName = `${v.processKey}-v${v.no}`;
  const download = (blob: Blob, name: string) => { const a = document.createElement("a"); a.href = URL.createObjectURL(blob); a.download = name; a.click(); };
  const exportAs = async (k: "bpmn" | "svg" | "png") => {
    setMenu(false);
    if (k === "bpmn") return download(new Blob([await xmlNow()], { type: "application/xml" }), `${fileName}.bpmn`);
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
    // drawn from the stages so far: after this the drawing is what counts
    const l = v.model?.lifecycle;
    if (l?.stages?.length && !l.detached && !(await dlg.confirm(t("Save the drawing?"), { ok: t("Save"),
      body: <p>{t("This flow is made from the Stages page. Once the drawing is saved, changes on Stages no longer change the flow.")}</p> }))) return;
    try {
      const xml = await xmlNow();
      const kept = drawingsOf();
      if (!kept) throw new NotConnected("flows");
      const r = await kept.save(v.id, { bpmn: xml, fiscalYear: fy ? Number(fy) : 0 }, (steps) => steps.map((x) => ({ ...x.binding, ...(binds[x.nodeId] ?? {}), nodeId: x.nodeId })));
      setDirty(false); loadFound();
      setMsg(r.warnings?.length ? r.warnings.join(", ") : t("Saved"));
      onSaved(r.version as V);
    } catch (x) { setE(whyText((x as Error).message)); }
  };
  const focus = (id: string) => {
    const el = get("elementRegistry").get(id);
    if (!el) return;
    get("selection").select(el);
    get("canvas").scrollToElement(el);
  };
  useAskedStep(nodes.length > 0, focus);

  // step settings
  const b: Binding = (cur && binds[cur.id]) || { nodeId: cur?.id ?? "", ui: "form" };
  const setB = (p: Partial<Binding>) => { if (!cur) return; setBinds((x) => ({ ...x, [cur.id]: { ...b, ...p, nodeId: cur.id } })); setDirty(true); };
  const route = (b.route ?? {}) as NonNullable<Binding["route"]>;
  const setR = (p: Partial<NonNullable<Binding["route"]>>) => setB({ route: { ...route, ...p } });
  const who = route.mode === "related" ? "related" : !route.mode || route.mode === "role" ? "role" : "rules";
  // settings that belong to the drawing itself, so they are versioned with it
  const ext = (el: El, k: string): string | undefined => el.businessObject.$attrs?.["cm:" + k];
  const setExt = (el: El, k: string, x?: string) => get("modeling").updateProperties(el, { ["cm:" + k]: x || undefined });
  const condOf = (el: El): string => lineCond(el.businessObject);
  const setCond = (el: El, x?: string) => get("modeling").updateProperties(el, { conditionExpression: x ? get("moddle").create("bpmn:FormalExpression", { body: "${" + x + "}" }) : undefined });
  // one piece of work, or one sub-case, for each row of a list
  const rowsOf = (el: El): string | undefined => el.businessObject.loopCharacteristics?.$attrs?.["cm:collection"];
  const setRows = (el: El, x?: string) => {
    const has = el.businessObject.loopCharacteristics;
    if (x && has?.$type === "bpmn:MultiInstanceLoopCharacteristics") { get("modeling").updateModdleProperties(el, has, { "cm:collection": x }); return; } // one after the other stays that way
    const loop = x ? get("moddle").create("bpmn:MultiInstanceLoopCharacteristics") : undefined;
    loop?.set("cm:collection", x); loop?.set("cm:elementVariable", "item");
    get("modeling").updateProperties(el, { loopCharacteristics: loop });
  };
  const timerOf = (el: El): any => (el.type === "bpmn:StartEvent" ? undefined : el.businessObject.eventDefinitions?.find((x: any) => x.$type === "bpmn:TimerEventDefinition"));
  const setTimer = (el: El, x?: string) => get("modeling").updateModdleProperties(el, timerOf(el), {
    timeDuration: x ? get("moddle").create("bpmn:FormalExpression", { body: x }) : undefined, timeDate: undefined, timeCycle: undefined });
  const usedForms = Object.values(binds).map((x) => forms.find((f) => f.key === x.formKey));
  const labelOf = (k: string) => v.model?.data.find((f) => f.key === k)?.label ?? k;
  // what conditions can ask about: case data, the forms of this flow and how each step ended
  const picks: PickField[] = pickFields(v.model, usedForms, humans.filter((h) => h.type === "bpmn:UserTask").map((h) => (
    { value: decides(h.businessObject, readPanel(ext(h, "panel"))?.decision), label: `${t("Outcome of")} ${h.businessObject.name || t(KIND[h.type])}`, type: "boolean",
      options: [{ value: "true", label: t("Approved") }, { value: "false", label: t("Rejected") }] })));
  const splits = (el?: El) => !!el && ["bpmn:ExclusiveGateway", "bpmn:InclusiveGateway"].includes(el.type);
  /** How a line out of a choice without a condition is taken. */
  const otherwise = (from: El | undefined, line: El) => {
    if (!from || !splits(from) || !isChoice(from.businessObject) || condOf(line)) return null;
    return from.type === "bpmn:ExclusiveGateway" && openLines(from.businessObject).length > 1
      ? <div className="ferr">{t("Say when this one is taken: only one outcome can be for every other case.")}</div>
      : <div className="small muted">{t("Otherwise: taken when no other condition fits.")}</div>;
  };
  const rename = (el: El, name: string) => { get("modeling").updateLabel(el, name); };
  const related = [
    { value: "requester", label: t("The requester") },
    ...humans.filter((h) => h.id !== cur?.id).map((h) => ({ value: `step:${h.id}`, label: `${t("Who did")} ${h.businessObject.name || h.id}` })),
  ];

  return (
    <div className="dg">
      {dlg.node}{unsaved}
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
              {/* a group says itself who takes part */}
              {!ext(cur, "panel") && <div className="dg-sec"><h4>{t("WHO DOES IT")}</h4>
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
                <>
                  <div className="lbl">{t("Not given to")}</div>
                  <NotSame value={route.notSame} onChange={(notSame) => setR({ notSame })} />
                  <div className="lbl">{t("One task per item of")}</div>
                  <Dropdown options={rowFields(v.model)} fmt={labelOf} value={rowsOf(cur)} onChange={(x) => setRows(cur, x)} placeholder="Only one task" />
                </>
              </div>}

              {cur.type === "bpmn:UserTask" && (
                <div className="dg-sec"><h4>{t("HOW IT IS DECIDED")}</h4>
                  <GroupStep key={cur.id} id={cur.id} panel={readPanel(ext(cur, "panel"))} sendBack={ext(cur, "sendBack")} roles={roles} fields={picks} people={peopleFields(v.model, usedForms)} amounts={amountFields(v.model)} forms={forms.map((f) => ({ value: f.key, label: f.name }))}
                    own={decides(cur.businessObject)}
                    earlier={humans.filter((h) => h.id !== cur.id && !ext(h, "panel")).map((h) => ({ value: h.id, label: h.businessObject.name || h.id }))}
                    onPanel={(p?: Panel) => { if (p && rowsOf(cur)) setRows(cur); if (p && route.notSame?.length) setR({ notSame: undefined }); setExt(cur, "panel", p && JSON.stringify(p)); }} onSendBack={(x) => setExt(cur, "sendBack", x)} />
                </div>
              )}

              <div className="dg-sec"><h4>{t("SCREEN")}</h4>
                <Dropdown options={forms.map((f) => ({ value: f.key, label: f.name }))} value={b.formKey} onChange={(x) => setB({ ui: "form", formKey: x })} placeholder={t("No form")} />
                {b.formKey && <div className="small" style={{ marginTop: 6 }}><Link href={`/designer/forms/${b.formKey}`}>{t("Open in form builder")}</Link></div>}
              </div>

              <div className="dg-sec"><h4>{t("TIME")}</h4>
                <div className="dg-2">
                  <div><div className="lbl">{t("Goal")}</div><DurPicker key={cur.id} list={TIME} value={b.goal} onChange={(x) => setB({ goal: x })} placeholder={t("None")} /></div>
                  <div><div className="lbl">{t("Deadline")}</div><DurPicker key={cur.id} list={TIME} value={b.sla} onChange={(x) => setB({ sla: x })} placeholder={t("None")} /></div>
                </div>
              </div>
            </>}

            {cur.type === "bpmn:CallActivity" && (
              <div className="dg-sec"><h4>{t("SUB-CASE")}</h4>
                <div className="lbl">{t("Case type")}</div>
                <Dropdown options={procs.map((p) => ({ value: p.key, label: p.name }))} value={cur.businessObject.calledElement} onChange={(x) => get("modeling").updateProperties(cur, { calledElement: x || undefined })} />
                <div className="lbl">{t("One sub-case per row of")}</div>
                <Dropdown options={rowFields(v.model, true)} fmt={labelOf} value={rowsOf(cur)} onChange={(x) => setRows(cur, x)} placeholder="Only one sub-case" />
                {rowsOf(cur) && <div className="small muted">{t("Each sub-case starts with the values of its row.")}</div>}
              </div>
            )}
            {timerOf(cur) && (
              <div className="dg-sec"><h4>{t("TIME")}</h4>
                <div className="lbl">{t(cur.type === "bpmn:BoundaryEvent" ? "After" : "Wait")}</div>
                <DurPicker key={cur.id} list={TIME} value={timerOf(cur).timeDuration?.body} onChange={(x) => setTimer(cur, x)} placeholder={timerOf(cur).timeDate?.body ?? timerOf(cur).timeCycle?.body ?? "—"} />
              </div>
            )}
            {cur.type === "bpmn:BusinessRuleTask" && (
              <div className="dg-sec"><h4>{t("RULE")}</h4>
                <div className="lbl">{t("Decision table")}</div>
                <Dropdown options={(v.model?.decisions ?? []).map((d) => ({ value: d.key, label: d.name }))} value={ext(cur, "decision")} onChange={(x) => setExt(cur, "decision", x)} />
                {!v.model?.decisions?.length && <div className="small muted">{t("Make a rule table on the Rules page first.")}</div>}
              </div>
            )}
            {cur.type === "bpmn:ServiceTask" && (
              <div className="dg-sec"><h4>{t("AUTOMATION")}</h4>
                <div className="lbl">{t("Integration")}</div>
                <Dropdown options={(v.model?.connectors ?? []).map((c) => ({ value: c.key, label: c.name }))} value={ext(cur, "connector")} onChange={(x) => setExt(cur, "connector", x)} />
                {!v.model?.connectors?.length && <div className="small muted">{t("Set up a connection on the Integrations page first.")}</div>}
              </div>
            )}
            {["bpmn:SendTask", "bpmn:ReceiveTask"].includes(cur.type) && (
              <div className="dg-sec"><h4>{t("MESSAGE")}</h4>
                <div className="lbl">{t("Name of the message")}</div>
                <input className="dg-in" value={ext(cur, "message") ?? ""} placeholder={cur.businessObject.name || ""}
                  onChange={(x) => get("modeling").updateProperties(cur, { messageRef: undefined, "cm:message": x.target.value || undefined })} />
                <div className="small muted">{t("The step that sends and the step that waits use the same name.")}</div>
              </div>
            )}

            {cur.type !== "bpmn:SequenceFlow" && cur.type !== "bpmn:EndEvent" && (
              <div className="dg-sec"><h4>{t("OUTCOMES")}</h4>
                {(cur.outgoing ?? []).filter((c) => c.type === "bpmn:SequenceFlow").map((c) => (
                  <div key={c.id} className="dg-outc"><div className="dg-out">
                    <input className="dg-in" value={c.businessObject.name ?? ""} placeholder={t("Outcome name")} onChange={(x) => rename(c, x.target.value)} />
                    <Dropdown options={nodes.filter((n) => n.id !== cur.id).map((n) => ({ value: n.id, label: n.businessObject.name || t(KIND[n.type] ?? n.type) }))} value={c.target?.id}
                      onChange={(x: string) => { const tg = get("elementRegistry").get(x); if (tg) get("modeling").reconnectEnd(c, tg, { x: tg.x + tg.width / 2, y: tg.y + tg.height / 2 }); }} />
                  </div>
                  {splits(cur) && <CondPicker expr={condOf(c)} fields={picks} add="Taken when…" onChange={(x) => setCond(c, x)} />}
                  {otherwise(cur, c)}
                  </div>
                ))}
                <Dropdown options={nodes.filter((n) => n.id !== cur.id).map((n) => ({ value: n.id, label: n.businessObject.name || t(KIND[n.type] ?? n.type) }))} value={undefined}
                  onChange={(x: string) => { const tg = get("elementRegistry").get(x); if (tg) get("modeling").connect(cur, tg); }} placeholder={t("+ Outcome to…")} />
              </div>
            )}

            {cur.type === "bpmn:SequenceFlow" && (
              <div className="dg-sec"><h4>{t("TAKEN WHEN")}</h4>
                <CondPicker key={cur.id} expr={condOf(cur)} fields={picks} onChange={(x) => setCond(cur, x)} />
                {otherwise(cur.source, cur)}
              </div>
            )}

            {HUMAN.includes(cur.type) && (
              <div className="dg-sec"><h4>{t("RUN THIS STEP")}</h4>
                <div className="dg-radios">
                  <button className={b.condition ? "" : "on"} onClick={() => setB({ condition: "" })}><span className="rb" /><span>{t("Always")}</span></button>
                  <button className={b.condition !== undefined && b.condition !== "" ? "on" : ""} onClick={() => setB({ condition: b.condition || " " })}><span className="rb" /><span>{t("Only when…")}</span></button>
                </div>
                {b.condition ? <><div className="lbl">{t("Condition")}</div><CondPicker key={cur.id} expr={b.condition.trim() || undefined} fields={picks} onChange={(x) => setB({ condition: x || " " })} /></> : null}
              </div>
            )}
          </>
        )}
      </aside>
    </div>
  );
}
