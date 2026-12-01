"use client";
// Read-only flow drawing: reads the BPMN 2.0 XML (positions and lanes come from
// its diagram section) and draws cards, curved connectors and lanes in the
// product's own style. The BPMN stays the source of truth; nothing here edits it.
import { useEffect, useMemo, useRef, useState } from "react";

type Kind = "task" | "event" | "gateway" | "boundary";
type Node = {
  id: string; kind: Kind; type: string; name: string; detail: string; icon: string; tone: string;
  x: number; y: number; w: number; h: number; ev?: string; gw?: string; end?: boolean; start?: boolean;
};
type Edge = { id: string; from: string; to: string; name: string };
type Lane = { id: string; name: string; x: number; y: number; w: number; h: number };
type Model = { nodes: Node[]; edges: Edge[]; lanes: Lane[]; width: number; height: number };

const SX = 1.35, SY = 1.05, PAD = 24, LANE_HEAD = 28;
const CARD_W = 210, CARD_H = 62, EV = 30, GW = 28, BD = 20;

const TASKS: Record<string, [string, string, string]> = {
  // BPMN type → [label, icon, tone]
  userTask: ["Task", "user", "people"], manualTask: ["Manual step", "hand", "people"],
  serviceTask: ["API call", "api", "auto"], businessRuleTask: ["Decision table", "rule", "auto"],
  scriptTask: ["Script", "script", "auto"], sendTask: ["Send message", "mail", "msg"],
  receiveTask: ["Wait for reply", "inbox", "msg"], callActivity: ["Sub-flow", "call", "auto"],
  subProcess: ["Sub-flow", "call", "auto"], task: ["Step", "step", "auto"],
};

const ICONS: Record<string, string> = {
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
  hand: '<path d="M7 11V5a1.5 1.5 0 0 1 3 0v5M10 10V4a1.5 1.5 0 0 1 3 0v6M13 10V5a1.5 1.5 0 0 1 3 0v7M16 12V8a1.5 1.5 0 0 1 3 0v6a7 7 0 0 1-7 7h-1a6 6 0 0 1-5-3l-2.5-4.5"/>',
  api: '<path d="M8 8l-4 4 4 4M16 8l4 4-4 4"/>', rule: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 10v10"/>',
  script: '<path d="M5 4h11l3 3v13H5zM9 10l-2 2 2 2M13 10l2 2-2 2"/>', mail: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/>',
  inbox: '<path d="M3 13h5l2 3h4l2-3h5M5 5h14l2 8v6H3v-6z"/>', call: '<rect x="3" y="7" width="12" height="12" rx="2"/><path d="M9 3h10a2 2 0 0 1 2 2v10"/>',
  step: '<rect x="5" y="5" width="14" height="14" rx="3"/>', play: '<path d="M8 5v14l11-7z"/>', stop: '<rect x="7" y="7" width="10" height="10" rx="1.5"/>',
  timer: '<circle cx="12" cy="13" r="8"/><path d="M12 9v4l3 2"/>', err: '<path d="M4 18 9 7l5 7 6-10"/>', signal: '<path d="M12 4 21 20H3z"/>',
  x: '<path d="M17 7 7 17M7 7l10 10"/>', xor: '<path d="M7 7l10 10M17 7 7 17"/>', and: '<path d="M12 5v14M5 12h14"/>',
  or: '<circle cx="12" cy="12" r="6"/>', evg: '<path d="M12 6l5 4-2 6H9l-2-6z"/>', check: '<path d="M20 6 9 17l-5-5"/>',
};
const Icon = ({ k }: { k: string }) => <svg viewBox="0 0 24 24" dangerouslySetInnerHTML={{ __html: ICONS[k] ?? ICONS.step }} />;

/** "P2D" → "2 days", "PT4H" → "4 hours"; anything else as written. */
function duration(iso: string): string {
  const m = /^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?)?$/.exec(iso);
  if (!m) return iso;
  const [, d, h, mi] = m;
  const p = (n: string | undefined, u: string) => (n ? `${n} ${u}${n === "1" ? "" : "s"}` : "");
  return [p(d, "day"), p(h, "hour"), p(mi, "minute")].filter(Boolean).join(" ");
}

const local = (e: Element) => e.localName;
const attr = (e: Element, name: string) => e.getAttribute(name) ?? e.getAttribute(`cm:${name}`) ?? "";

export function parseFlow(xml: string): Model | null {
  if (!xml) return null;
  const doc = new DOMParser().parseFromString(xml, "application/xml");
  if (doc.getElementsByTagName("parsererror").length) return null;
  const byId = new Map<string, Element>();
  for (const e of Array.from(doc.getElementsByTagName("*"))) { const id = e.getAttribute("id"); if (id) byId.set(id, e); }
  const bounds = new Map<string, { x: number; y: number; w: number; h: number }>();
  for (const s of Array.from(doc.getElementsByTagNameNS("*", "BPMNShape"))) {
    const b = s.getElementsByTagNameNS("*", "Bounds")[0];
    const ref = s.getAttribute("bpmnElement");
    if (b && ref) bounds.set(ref, { x: +b.getAttribute("x")!, y: +b.getAttribute("y")!, w: +b.getAttribute("width")!, h: +b.getAttribute("height")! });
  }
  if (!bounds.size) return null;
  let minX = Infinity, minY = Infinity;
  bounds.forEach((b) => { minX = Math.min(minX, b.x); minY = Math.min(minY, b.y); });
  const hasLanes = Array.from(bounds.keys()).some((k) => byId.get(k) && local(byId.get(k)!) === "lane");
  const ox = PAD + (hasLanes ? LANE_HEAD + 12 : 0);
  const cx = (b: { x: number; w: number }) => ox + (b.x + b.w / 2 - minX) * SX;
  const cy = (b: { y: number; h: number }) => PAD + (b.y + b.h / 2 - minY) * SY;

  const nodes: Node[] = [], lanes: Lane[] = [];
  bounds.forEach((b, id) => {
    const el = byId.get(id);
    if (!el) return;
    const t = local(el), name = el.getAttribute("name") ?? "";
    if (t === "lane") {
      lanes.push({ id, name, x: PAD, y: PAD + (b.y - minY) * SY, w: 0, h: b.h * SY });
      return;
    }
    if (t === "participant" || t === "sequenceFlow" || t === "textAnnotation" || t === "dataObjectReference") return;
    const defs = Array.from(el.children).map(local);
    const ev = defs.find((d) => d.endsWith("EventDefinition"))?.replace("EventDefinition", "");
    if (t.endsWith("Event")) {
      const kind: Kind = t === "boundaryEvent" ? "boundary" : "event";
      const s = kind === "boundary" ? BD : EV;
      nodes.push({ id, kind, type: t, name, detail: "", icon: ev === "timer" ? "timer" : ev === "message" ? "mail" : ev === "error" ? "err" : ev === "signal" ? "signal" : ev === "terminate" ? "x" : t === "startEvent" ? "play" : "stop",
        tone: ev === "error" ? "err" : ev === "timer" ? "time" : ev === "message" ? "msg" : "", ev, start: t === "startEvent", end: t === "endEvent",
        x: cx(b) - s / 2, y: cy(b) - s / 2, w: s, h: s });
      return;
    }
    if (t.endsWith("Gateway")) {
      const gw = t === "parallelGateway" ? "and" : t === "inclusiveGateway" ? "or" : t === "eventBasedGateway" ? "evg" : "xor";
      nodes.push({ id, kind: "gateway", type: t, name, detail: "", icon: gw, tone: "", gw, x: cx(b) - GW / 2, y: cy(b) - GW / 2, w: GW, h: GW });
      return;
    }
    const [label, icon, tone] = TASKS[t] ?? TASKS.task;
    const role = attr(el, "role"), sla = attr(el, "sla"), form = attr(el, "form"), rule = attr(el, "rule");
    const detail = [role || rule || form, sla && duration(sla)].filter(Boolean).join(" · ");
    nodes.push({ id, kind: "task", type: t, name: name || id, detail, icon, tone, x: cx(b) - CARD_W / 2, y: cy(b) - CARD_H / 2, w: CARD_W, h: CARD_H });
  });

  // spread cards that the wider card size made overlap, row by row
  const rows = new Map<number, Node[]>();
  for (const n of nodes) if (n.kind === "task") { const k = Math.round((n.y + n.h / 2) / 20); rows.set(k, [...(rows.get(k) ?? []), n]); }
  rows.forEach((r) => { r.sort((a, b) => a.x - b.x); for (let i = 1; i < r.length; i++) { const gap = r[i - 1].x + r[i - 1].w + 36 - r[i].x; if (gap > 0) r[i].x += gap; } });

  const edges: Edge[] = [];
  for (const f of Array.from(doc.getElementsByTagNameNS("*", "sequenceFlow"))) {
    const from = f.getAttribute("sourceRef") ?? "", to = f.getAttribute("targetRef") ?? "";
    if (nodes.some((n) => n.id === from) && nodes.some((n) => n.id === to)) edges.push({ id: f.getAttribute("id") ?? `${from}>${to}`, from, to, name: f.getAttribute("name") ?? "" });
  }
  const width = Math.max(...nodes.map((n) => n.x + n.w)) + PAD + 60;
  const height = Math.max(...nodes.map((n) => n.y + n.h), ...lanes.map((l) => l.y + l.h)) + PAD + 40;
  lanes.forEach((l) => { l.w = width - PAD; });
  return { nodes, edges, lanes, width, height };
}

function edgePath(a: Node, b: Node, bottom: number): { d: string; lx: number; ly: number; back: boolean } {
  const ax = a.kind === "boundary" ? a.x + a.w / 2 : a.x + a.w, ay = a.kind === "boundary" ? a.y + a.h : a.y + a.h / 2;
  const bx = b.x, by = b.y + b.h / 2;
  if (a.kind === "boundary") {
    if (b.y > ay + 10) { // target below: drop into its top
      const tx = Math.min(Math.max(ax, b.x + 24), b.x + b.w - 24);
      return { d: `M${ax},${ay} C ${ax},${(ay + b.y) / 2} ${tx},${(ay + b.y) / 2} ${tx},${b.y - 4}`, lx: ax + 8, ly: (ay + b.y) / 2, back: false };
    }
    return { d: `M${ax},${ay} C ${ax},${by} ${bx - 50},${by} ${bx - 4},${by}`, lx: ax + 8, ly: (ay + by) / 2, back: false };
  }
  if (bx < ax - 10) { // loops back: run underneath
    const y = bottom, sx = a.x + a.w / 2, tx = b.x + b.w / 2;
    return { d: `M${sx},${a.y + a.h} C ${sx},${y} ${sx},${y} ${sx - 30},${y} L ${tx + 30},${y} C ${tx},${y} ${tx},${y} ${tx},${b.y + b.h + 4}`, lx: (sx + tx) / 2, ly: y - 7, back: true };
  }
  const c = Math.max(24, (bx - ax) / 2);
  return { d: `M${ax},${ay} C ${ax + c},${ay} ${bx - c},${by} ${bx - 4},${by}`, lx: ax + 8, ly: (ay === by ? ay : ay + (by - ay) * 0.15) - 6, back: false };
}

export type FlowDiagramProps = {
  xml: string;
  /** steps the case has finished */
  done?: string[];
  /** steps the case is on now */
  active?: string[];
  /** small figures under a step (monitor) */
  labels?: Record<string, string>;
  /** load per step: 1 some, 2 busy, 3 overdue */
  heat?: Record<string, 0 | 1 | 2 | 3>;
  selected?: string;
  onSelect?: (id: string) => void;
};

const MIN_ZOOM = 0.9;

export function FlowDiagram({ xml, done = [], active = [], labels = {}, heat = {}, selected, onSelect }: FlowDiagramProps) {
  const model = useMemo(() => parseFlow(xml), [xml]);
  const box = useRef<HTMLDivElement>(null);
  const [zoom, setZoom] = useState(1);
  const fit = () => {
    if (!model || !box.current) return;
    setZoom(Math.max(MIN_ZOOM, Math.min(1, (box.current.clientWidth - 8) / model.width)));
  };
  useEffect(fit, [model]); // eslint-disable-line react-hooks/exhaustive-deps

  if (!model) return <div className="fd-empty">—</div>;
  const doneSet = new Set(done), activeSet = new Set(active);
  const byId = new Map(model.nodes.map((n) => [n.id, n]));
  const bottom = Math.max(...model.nodes.map((n) => n.y + n.h)) + 26;
  const walked = (e: Edge) => doneSet.has(e.from) && (doneSet.has(e.to) || activeSet.has(e.to));
  const anyState = done.length + active.length > 0;

  return (
    <div className="fd-wrap">
      <div className="fd" ref={box} style={{ height: Math.min(600, model.height * zoom + 16) }}>
        <div className="fd-stage" style={{ width: model.width, height: model.height, transform: `scale(${zoom})` }}>
          {model.lanes.map((l, i) => (
            <div key={l.id} className={`fd-lane${i % 2 ? " alt" : ""}`} style={{ left: l.x, top: l.y, width: l.w, height: l.h }}>
              <span className="fd-lname">{l.name}</span>
            </div>
          ))}
          <svg className="fd-edges" width={model.width} height={model.height}>
            <defs><marker id="fd-ar" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0,0L10,5L0,10z" className="fd-arh" /></marker><marker id="fd-arg" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0,0L10,5L0,10z" className="fd-arh run" /></marker></defs>
            {model.edges.map((e) => {
              const a = byId.get(e.from)!, b = byId.get(e.to)!;
              const p = edgePath(a, b, bottom);
              const run = walked(e);
              return <path key={e.id} d={p.d} markerEnd={run ? "url(#fd-arg)" : "url(#fd-ar)"} className={`fd-e${run ? " run" : anyState && !run ? " dim" : ""}${p.back ? " back" : ""}`} />;
            })}
          </svg>
          {model.edges.map((e) => {
            if (!e.name) return null;
            const p = edgePath(byId.get(e.from)!, byId.get(e.to)!, bottom);
            return <span key={`l-${e.id}`} className="fd-elab" style={{ left: p.lx, top: p.ly }}>{e.name}</span>;
          })}
          {model.nodes.map((n) => {
            const st = activeSet.has(n.id) ? " cur" : doneSet.has(n.id) ? " ran" : anyState ? " dim" : "";
            const h = heat[n.id] ?? 0, sel = selected === n.id ? " sel" : "";
            const click = onSelect ? () => onSelect(n.id) : undefined;
            const label = labels[n.id];
            if (n.kind === "task") return (
              <div key={n.id} className={`fd-card t-${n.tone}${st}${sel}${h ? ` heat-${h}` : ""}`} style={{ left: n.x, top: n.y }} onClick={click} title={n.name}>
                <span className="fd-tile"><Icon k={n.icon} /></span>
                <span className="fd-t"><small>{TASKS[n.type]?.[0] ?? "Step"}</small><b>{n.name}</b>{n.detail && <i>{n.detail}</i>}</span>
                {doneSet.has(n.id) && <span className="fd-ok"><Icon k="check" /></span>}
                {label && <span className={`fd-fig${h === 3 ? " hot" : ""}`}>{label}</span>}
              </div>
            );
            if (n.kind === "gateway") return (
              <div key={n.id} className="fd-gwbox" style={{ left: n.x, top: n.y }} onClick={click}>
                <div className={`fd-gw${st}${sel}`}><Icon k={n.icon} /></div>
                {n.name && <span className="fd-cap">{n.name}</span>}
              </div>
            );
            return (
              <div key={n.id} className="fd-evbox" style={{ left: n.x, top: n.y }} onClick={click}>
                <div className={`fd-ev${n.start ? " start" : ""}${n.end ? " end" : ""}${n.kind === "boundary" || (!n.start && !n.end) ? " mid" : ""} t-${n.tone}${st}${sel}`} style={{ width: n.w, height: n.h }}><Icon k={n.icon} /></div>
                {n.name && n.kind !== "boundary" && <span className="fd-cap">{n.name}</span>}
                {label && <span className="fd-fig">{label}</span>}
              </div>
            );
          })}
        </div>
      </div>
      <div className="fd-zoom">
        <button type="button" aria-label="Zoom out" onClick={() => setZoom((z) => Math.max(0.4, z * 0.85))}>−</button>
        <span>{Math.round(zoom * 100)}%</span>
        <button type="button" aria-label="Zoom in" onClick={() => setZoom((z) => Math.min(1.6, z * 1.15))}>+</button>
        <button type="button" aria-label="Fit" onClick={fit}>⤢</button>
      </div>
    </div>
  );
}
