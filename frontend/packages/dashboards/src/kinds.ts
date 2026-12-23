// The ways a chart is drawn and which of them fit what a panel counts.
import { timeOf, type Widget } from "./model.ts";

export type Kind = "bars" | "stacked" | "full" | "lines" | "area" | "combo" | "donut" | "gauge" | "heat" | "treemap" | "radar" | "flow" | "table";
export const KINDS: { value: Kind; label: string }[] = [
  { value: "bars", label: "Bars" }, { value: "stacked", label: "Stacked bars" }, { value: "full", label: "Bars to 100%" }, { value: "lines", label: "Lines" }, { value: "area", label: "Filled areas" },
  { value: "combo", label: "Bars with a line" }, { value: "donut", label: "Donut" }, { value: "gauge", label: "Gauge" }, { value: "heat", label: "Heat map" },
  { value: "treemap", label: "Boxes by size" }, { value: "radar", label: "Radar" }, { value: "flow", label: "Flows" }, { value: "table", label: "Table" },
];
export const kindOf = (w: Widget) => (w.chart || "bars") as Kind;
const plain = (w: Widget) => (w.measures ?? []).filter((m) => !m.hide);

/** What a kind still needs before it says anything; undefined: it fits (drawnAs in dashkinds.go). */
export function lacks(w: Widget, kind = kindOf(w)): string | undefined {
  const ms = plain(w), whole = !ms.length || ["count", "sum"].includes(ms[0].agg);
  if (["heat", "flow"].includes(kind) && (!w.groupBy || !w.splitBy)) return "This kind shows two fields: choose what to group by and what to split by.";
  if (["stacked", "full"].includes(kind) && !w.splitBy && ms.length < 2) return "This kind shows the parts of each bar: choose what to split by, or add a second measure.";
  if (kind === "combo" && (w.splitBy || ms.length < 2)) return "The line is a second measure: add one and split by nothing.";
  if (["lines", "area"].includes(kind) && !w.groupBy) return "Choose what to group by.";
  if (["donut", "treemap"].includes(kind) && w.splitBy) return "This kind shows one field: split by nothing.";
  if (!whole && (["stacked", "full", "donut", "treemap", "flow"].includes(kind) || (kind === "area" && (!!w.splitBy || ms.length > 1)))) return "Parts of a whole are a number or a sum, not an average.";
  return undefined;
}
/** The kind that is drawn: bars where what is counted does not fit. */
export const drawnAs = (w: Widget, rows: number): Kind => (lacks(w) || (kindOf(w) === "radar" && rows < 3) ? "bars" : kindOf(w));

/** The kind that suits what is counted. */
export function suggest(w: Widget, choices?: number): Kind {
  const ms = plain(w), time = timeOf(w.groupBy);
  if (w.rows === "#moves" || (w.groupBy?.startsWith("move.") && w.splitBy?.startsWith("move."))) return "flow";
  if (!w.groupBy) return ms.length === 1 && (ms[0].goal || ms[0].goalFrom) ? "gauge" : "bars";
  if (w.splitBy) return time ? "stacked" : (choices ?? 0) > 6 ? "heat" : "stacked";
  if (ms.length === 2 && ms.some((m) => m.agg === "calc" && m.op === "percent") && !ms.every((m) => m.agg === "calc")) return "combo";
  if (time) return ms.length > 1 || time.unit === "day" || time.unit === "week" ? "lines" : "bars";
  if (ms.length === 1 && choices && choices > 1 && choices <= 5 && ["count", "sum"].includes(ms[0].agg)) return "donut";
  return "bars";
}

/** Choosing a kind: a donut has few parts, the rest of the groups together. */
export const withKind = (w: Widget, kind: Kind): Partial<Widget> => ({ chart: kind, ...(kind === "donut" && w.groupBy && !w.limit && !timeOf(w.groupBy) ? { limit: 5, others: true } : {}) });

/** The measure "bars with a line" draws as the line: a percentage, or else the last one (lineMeasure in dashpanel.go). */
export function lineMeasure(cols: { measure: number; kind?: string; format?: string }[]): number {
  const own = cols.filter((c) => !c.kind), pc = own.find((c) => c.format === "percent");
  return pc ? pc.measure : own.length > 1 ? own[own.length - 1].measure : -1;
}
/** The parts of a whole laid out as boxes whose areas are their sizes, row by row, as square as possible. */
export function tiles(vals: number[], W: number, H: number): { x: number; y: number; w: number; h: number }[] {
  const total = vals.reduce((a, v) => a + Math.max(0, v), 0), out = vals.map(() => ({ x: 0, y: 0, w: 0, h: 0 }));
  if (!total) return out;
  const order = vals.map((_, i) => i).filter((i) => vals[i] > 0).sort((a, b) => vals[b] - vals[a]), k = (W * H) / total;
  let x = 0, y = 0, w = W, h = H, at = 0;
  const worst = (row: number[], side: number) => { const s = row.reduce((a, i) => a + vals[i] * k, 0); return Math.max(...row.map((i) => Math.max((side * side * vals[i] * k) / (s * s), (s * s) / (side * side * vals[i] * k)))); };
  while (at < order.length) {
    const side = Math.min(w, h), row = [order[at++]];
    while (at < order.length && worst([...row, order[at]], side) <= worst(row, side)) row.push(order[at++]);
    const s = row.reduce((a, i) => a + vals[i] * k, 0), thick = s / side;
    let p = 0;
    for (const i of row) {
      const long = (vals[i] * k) / thick;
      out[i] = w >= h ? { x, y: y + p, w: thick, h: long } : { x: x + p, y, w: long, h: thick };
      p += long;
    }
    if (w >= h) { x += thick; w -= thick; } else { y += thick; h -= thick; }
  }
  return out;
}
