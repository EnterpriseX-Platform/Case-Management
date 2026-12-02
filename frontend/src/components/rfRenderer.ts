// A bpmn-js renderer in the look of the case flow diagram (FlowDiagram): cards
// with a type tile, a small type line and the step name; small events and
// gateways; soft, rounded connections. The editor keeps every bpmn-js feature
// (palette, context pad, moving, connecting); only the drawing changes.
import BaseRenderer from "diagram-js/lib/draw/BaseRenderer";
import { append as svgAppend, attr as svgAttr, create as svgCreate, classes as svgClasses } from "tiny-svg";

const INK = "var(--cds-text-primary)", LINE = "var(--cds-text-secondary)", BORDER = "var(--cds-border-subtle)", MUTED = "var(--cds-text-secondary)";
const CARD = "var(--cds-layer-01)", TILE = "var(--cds-layer-02)", ACCENT = "var(--cds-interactive)", ON = "var(--cds-text-on-color, #fff)";
const FONT = "var(--font, IBM Plex Sans, IBM Plex Sans Thai, sans-serif)";
const R = "var(--cm-radius, 0px)";

const ICONS: Record<string, string> = {
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
  hand: '<path d="M7 11V5a1.5 1.5 0 0 1 3 0v5M10 10V4a1.5 1.5 0 0 1 3 0v6M13 10V5a1.5 1.5 0 0 1 3 0v7M16 12V8a1.5 1.5 0 0 1 3 0v6a7 7 0 0 1-7 7h-1a6 6 0 0 1-5-3l-2.5-4.5"/>',
  api: '<path d="M8 8l-4 4 4 4M16 8l4 4-4 4"/>', rule: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 10v10"/>',
  script: '<path d="M5 4h11l3 3v13H5zM9 10l-2 2 2 2M13 10l2 2-2 2"/>', mail: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/>',
  inbox: '<path d="M3 13h5l2 3h4l2-3h5M5 5h14l2 8v6H3v-6z"/>', call: '<rect x="3" y="7" width="12" height="12" rx="2"/><path d="M9 3h10a2 2 0 0 1 2 2v10"/>',
  step: '<rect x="5" y="5" width="14" height="14" rx="3"/>', play: '<path d="M8 5v14l11-7z"/>', stop: '<rect x="7" y="7" width="10" height="10" rx="1.5"/>',
  timer: '<circle cx="12" cy="13" r="8"/><path d="M12 9v4l3 2"/>', signal: '<path d="M12 4 21 20H3z"/>', err: '<path d="M4 18 9 7l5 7 6-10"/>',
  xor: '<path d="M7 7l10 10M17 7 7 17"/>', and: '<path d="M12 5v14M5 12h14"/>', or: '<circle cx="12" cy="12" r="6"/>', evg: '<path d="M12 6l5 4-2 6H9l-2-6z"/>',
};

const TASKS: Record<string, [string, string, string, string]> = { // type → label, icon, tile fill, icon colour
  "bpmn:UserTask": ["Task", "user", ACCENT, ON],
  "bpmn:ManualTask": ["Manual", "hand", ACCENT, ON],
  "bpmn:Task": ["Step", "step", TILE, INK],
  "bpmn:ServiceTask": ["API call", "api", TILE, INK],
  "bpmn:BusinessRuleTask": ["Decision", "rule", TILE, INK],
  "bpmn:ScriptTask": ["Script", "script", TILE, INK],
  "bpmn:SendTask": ["Send", "mail", TILE, INK],
  "bpmn:ReceiveTask": ["Receive", "inbox", TILE, INK],
  "bpmn:CallActivity": ["Sub-process", "call", TILE, INK],
  "bpmn:SubProcess": ["Sub-process", "call", TILE, INK],
};

/** Sets presentation values as style, so theme variables (var(--…)) resolve. */
function paint(el: SVGElement, st: Record<string, string | number>) {
  el.setAttribute("style", Object.entries(st).map(([k, v]) => `${k}:${v}`).join(";"));
}

function icon(parent: SVGElement, k: string, x: number, y: number, size: number, color: string) {
  const g = svgCreate("g");
  svgAttr(g, { transform: `translate(${x},${y}) scale(${size / 24})` });
  paint(g, { fill: "none", stroke: color, "stroke-width": 1.8, "stroke-linecap": "round", "stroke-linejoin": "round" });
  g.innerHTML = ICONS[k] ?? ICONS.step;
  svgAppend(parent, g);
  return g;
}

function text(parent: SVGElement, s: string, x: number, y: number, a: Record<string, string | number>) {
  const t = svgCreate("text");
  svgAttr(t, { x, y });
  paint(t, a);
  t.textContent = s;
  svgAppend(parent, t);
  return t;
}

/** Cuts a name to the width it may use (an estimate: no layout pass in the renderer). */
function fit(s: string, px: number, size: number) {
  const max = Math.max(4, Math.floor(px / (size * 0.56)));
  return s.length > max ? s.slice(0, max - 1) + "…" : s;
}

/** Splits a name into lines that fit (at spaces when there are any; Thai has none). */
function wrap(s: string, px: number, size: number, max: number) {
  const per = Math.max(4, Math.floor(px / (size * 0.56)));
  const out: string[] = [];
  let rest = s.trim();
  while (rest && out.length < max) {
    if (rest.length <= per) { out.push(rest); rest = ""; break; }
    let cut = rest.lastIndexOf(" ", per);
    if (cut < per / 2) cut = per;
    out.push(rest.slice(0, cut).trim());
    rest = rest.slice(cut).trim();
  }
  if (rest && out.length) out[out.length - 1] = fit(out[out.length - 1] + rest, px, size);
  return out;
}

function eventKind(bo: any): string {
  const d = bo.eventDefinitions?.[0]?.$type ?? "";
  if (d.includes("Timer")) return "timer";
  if (d.includes("Message")) return "mail";
  if (d.includes("Signal")) return "signal";
  if (d.includes("Error")) return "err";
  return "";
}

/** Rounded corners on the waypoints, so turns are soft instead of square. */
function roundedPath(pts: { x: number; y: number }[], r = 10) {
  // repeated points (a bend on a bend) would divide by zero
  const wp = pts.filter((q, i) => i === 0 || q.x !== pts[i - 1].x || q.y !== pts[i - 1].y);
  if (wp.length < 2) return "";
  let d = `M${wp[0].x},${wp[0].y}`;
  for (let i = 1; i < wp.length - 1; i++) {
    const p = wp[i - 1], c = wp[i], n = wp[i + 1];
    const d1 = Math.hypot(c.x - p.x, c.y - p.y), d2 = Math.hypot(n.x - c.x, n.y - c.y);
    const k = Math.min(r, d1 / 2, d2 / 2);
    const a = { x: c.x - ((c.x - p.x) / d1) * k, y: c.y - ((c.y - p.y) / d1) * k };
    const b = { x: c.x + ((n.x - c.x) / d2) * k, y: c.y + ((n.y - c.y) / d2) * k };
    d += ` L${a.x},${a.y} Q${c.x},${c.y} ${b.x},${b.y}`;
  }
  const l = wp[wp.length - 1];
  return d + ` L${l.x},${l.y}`;
}

let markerSeq = 0;

export default class RfRenderer extends BaseRenderer {
  static $inject = ["eventBus", "canvas"];
  private marker: string;

  constructor(eventBus: any, canvas: any) {
    super(eventBus, 1500);
    this.marker = `rf-ar-${++markerSeq}`;
    const defs = svgCreate("defs");
    const m = svgCreate("marker");
    svgAttr(m, { id: this.marker, viewBox: "0 0 10 10", refX: 9, refY: 5, markerWidth: 7, markerHeight: 7, orient: "auto" });
    const p = svgCreate("path");
    svgAttr(p, { d: "M0,0L10,5L0,10z" });
    paint(p, { fill: LINE, "fill-opacity": 0.75 });
    svgAppend(m, p);
    svgAppend(defs, m);
    svgAppend(canvas._svg, defs);
  }

  canRender(el: any) {
    const t = el.type as string;
    if (el.labelTarget) return false;
    return !!TASKS[t] || t.endsWith("Event") || t.endsWith("Gateway") || t === "bpmn:SequenceFlow";
  }

  drawShape(parent: SVGElement, el: any) {
    const t = el.type as string, bo = el.businessObject, w = el.width, h = el.height;
    if (TASKS[t]) {
      const [label, ic, fill, col] = TASKS[t];
      const card = svgCreate("rect");
      svgAttr(card, { x: 0, y: 0, width: w, height: h });
      paint(card, { fill: CARD, stroke: BORDER, "stroke-width": 1, rx: R, ry: R });
      svgAppend(parent, card);
      const ts = Math.min(30, h - 16), ty = (h - ts) / 2;
      const tile = svgCreate("rect");
      svgAttr(tile, { x: 8, y: ty, width: ts, height: ts });
      paint(tile, { fill, rx: R, ry: R });
      svgAppend(parent, tile);
      icon(parent, ic, 8 + ts * 0.2, ty + ts * 0.2, ts * 0.6, col);
      const tx = 8 + ts + 8, room = w - tx - 6;
      const multi = bo.loopCharacteristics ? (bo.loopCharacteristics.isSequential ? " ≡" : " ⦀") : "";
            const lines = wrap(bo.name || "", room, 12, 2);
      const top = h / 2 - (lines.length > 1 ? 15 : 6);
      text(parent, (label + multi).toUpperCase(), tx, top, { fill: MUTED, "font-size": 9.5, "font-weight": 600, "letter-spacing": "0.04em", "font-family": FONT });
      lines.forEach((l, i) => text(parent, l, tx, top + 15 + i * 15, { fill: INK, "font-size": 12, "font-weight": 600, "font-family": FONT }));
      return card;
    }
    if (t.endsWith("Event")) {
      const r = Math.min(w, h) / 2, cx = w / 2, cy = h / 2;
      const c = svgCreate("circle");
      const k = eventKind(bo);
      if (t === "bpmn:StartEvent") {
        svgAttr(c, { cx, cy, r });
        paint(c, { fill: ACCENT, stroke: ACCENT });
        svgAppend(parent, c);
        icon(parent, k || "play", cx - r * 0.5, cy - r * 0.5, r, ON);
      } else if (t === "bpmn:EndEvent") {
        svgAttr(c, { cx, cy, r: r - 1.5 });
        paint(c, { fill: CARD, stroke: INK, "stroke-width": 3 });
        svgAppend(parent, c);
        icon(parent, "stop", cx - r * 0.45, cy - r * 0.45, r * 0.9, INK);
      } else {
        svgAttr(c, { cx, cy, r });
        paint(c, { fill: CARD, stroke: LINE, "stroke-width": 1.5, ...(bo.cancelActivity === false ? { "stroke-dasharray": "3 2" } : {}) });
        svgAppend(parent, c);
        const inner = svgCreate("circle");
        svgAttr(inner, { cx, cy, r: r - 3.5 });
        paint(inner, { fill: "none", stroke: LINE, "stroke-width": 1 });
        svgAppend(parent, inner);
        if (k) icon(parent, k, cx - r * 0.5, cy - r * 0.5, r, LINE);
      }
      return c;
    }
    if (t.endsWith("Gateway")) {
      const s = Math.min(w, h), cx = w / 2, cy = h / 2, d = s * 0.42;
      const g = svgCreate("path");
      svgAttr(g, { d: `M${cx},${cy - d} L${cx + d},${cy} L${cx},${cy + d} L${cx - d},${cy} Z` });
      paint(g, { fill: CARD, stroke: LINE, "stroke-width": 1.5, "stroke-linejoin": "round" });
      svgAppend(parent, g);
      const k = t.includes("Parallel") ? "and" : t.includes("Inclusive") ? "or" : t.includes("EventBased") ? "evg" : "xor";
      icon(parent, k, cx - d * 0.5, cy - d * 0.5, d, INK);
      return g;
    }
    return svgCreate("g");
  }

  drawConnection(parent: SVGElement, el: any) {
    const p = svgCreate("path");
    const back = el.waypoints.length > 1 && el.waypoints[el.waypoints.length - 1].x < el.waypoints[0].x - 20;
    svgAttr(p, { d: roundedPath(el.waypoints), "marker-end": `url(#${this.marker})` });
    paint(p, { fill: "none", stroke: LINE, "stroke-opacity": 0.65, "stroke-width": 1.6, ...(back ? { "stroke-dasharray": "5 4" } : {}) });
    svgClasses(p).add("rf-flow");
    svgAppend(parent, p);
    return p;
  }

  getShapePath(el: any) {
    const { x, y, width: w, height: h } = el;
    if ((el.type as string).endsWith("Event")) {
      const r = Math.min(w, h) / 2;
      return `M${x + w / 2},${y + h / 2 - r} a${r},${r} 0 1,1 0,${2 * r} a${r},${r} 0 1,1 0,${-2 * r}z`;
    }
    return `M${x},${y}h${w}v${h}h${-w}z`;
  }

  getConnectionPath(el: any) {
    return roundedPath(el.waypoints);
  }
}

export const rfRendererModule = { __init__: ["rfRenderer"], rfRenderer: ["type", RfRenderer] };
