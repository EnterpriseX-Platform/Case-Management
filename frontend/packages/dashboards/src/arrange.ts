// A ready arrangement of the panels, chosen from what each one measures: the
// figures first, then how things go over time with the parts of the whole
// beside it, then groups in pairs, and what is a list at the end.
import { rowsFor } from "./grid.ts";
import { timeOf, type Pos, type Widget } from "./model.ts";

type Kind = "text" | "figures" | "band" | "time" | "part" | "group" | "list";
const PARTS = ["donut", "gauge", "treemap", "radar"];
export function kindOf(w: Widget): Kind {
  if (w.type === "text") return "text";
  if (w.type === "figures") return "figures";
  if (w.type === "sla") return "band";
  if (w.type !== "chart") return "list"; // tables, work, queries of other systems
  if (w.chart === "table") return "list";
  return PARTS.includes(w.chart ?? "") ? "part" : timeOf(w.groupBy) ? "time" : "group";
}

/** The same panels, each with its place. What stands under a section heading stays under it. */
export function arrange(ws: Widget[]): Widget[] {
  const out = ws.slice();
  let y = 0;
  const put = (i: number, x: number, w: number, h: number) => { out[i] = { ...ws[i], w: Math.max(1, Math.round(w / 2)), pos: { x, y, w, h } satisfies Pos }; };
  const part = (is: number[]) => {
    const of = (...k: Kind[]) => is.filter((i) => k.includes(kindOf(ws[i])));
    // a text before everything else introduces the page; the others close it
    const lead = is.length && kindOf(ws[is[0]]) === "text" ? [is[0]] : [], small = of("part"), groups = of("group");
    for (const i of [...lead, ...of("figures"), ...of("band")]) { const h = rowsFor(ws[i], 24); put(i, 0, 24, h); y += h; }
    for (const i of of("time")) { const beside = small.shift() ?? (groups.length % 2 ? groups.shift() : undefined); put(i, 0, beside === undefined ? 24 : 15, 9); if (beside !== undefined) put(beside, 15, 9, 9); y += 9; }
    if (groups.length % 2 && small.length) { put(groups.shift()!, 0, 15, 9); put(small.shift()!, 15, 9, 9); y += 9; }
    while (groups.length) { const two = groups.splice(0, 2); two.forEach((i, n) => put(i, n * 12, two.length > 1 ? 12 : 24, 9)); y += 9; }
    while (small.length) { const row = small.splice(0, small.length === 4 ? 2 : 3), w = 24 / row.length; row.forEach((i, n) => put(i, n * w, w, 8)); y += 8; }
    for (const i of of("list")) { const h = Math.max(8, Math.min(12, ws[i].pos?.h ?? 9)); put(i, 0, 24, h); y += h; }
    for (const i of of("text").filter((x) => !lead.includes(x))) { const h = rowsFor(ws[i], 24); put(i, 0, 24, h); y += h; }
  };
  // reading order on the page, not the order they were made in
  const order = ws.map((_, i) => i);
  if (ws.every((w) => w.pos)) order.sort((a, b) => ws[a].pos!.y - ws[b].pos!.y || ws[a].pos!.x - ws[b].pos!.x);
  let now: number[] = [];
  for (const i of order) if (ws[i].row) { part(now); now = []; put(i, 0, 24, 1); y += 1; } else now.push(i);
  part(now);
  return out;
}
