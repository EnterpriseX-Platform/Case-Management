// Where the panels of a dashboard stand on its 24 columns.
import type { Pos, Widget } from "./model.ts";

export const ROW_H = 36;
export const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));
const overlap = (a: Pos, b: Pos) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

/** How many rows a panel needs: a sentence or a few figures take no more room than they fill. */
export function rowsFor(w: Widget, width: number): number {
  const px = width * 46 - 24, title = 40;
  if (w.type === "sla") return 4;
  if (w.type === "text") return Math.min(8, Math.max(2, Math.ceil((title + 24 * (w.text ?? "").split("\n").reduce((n, l) => n + Math.max(1, Math.ceil((l.length * 7.5) / px)), 0) + 8) / (ROW_H + 8))));
  if (w.type === "figures") {
    const ms = (w.measures ?? []).filter((m) => !m.hide), n = ms.length || 1, first = n > 2 ? 1 : 0, places = n + first, rows = Math.ceil(places / Math.max(1, Math.min(places, Math.floor(px / 150)))); // the first of several stands larger
    return Math.min(10, Math.ceil((title + rows * (ms.some((m) => m.goal || m.goalFrom) ? (w.compare ? 128 : 112) : w.compare ? 92 : 64) + first * 14 + 8) / (ROW_H + 8)));
  }
  return w.type === "chart" && w.chart === "gauge" && !w.groupBy ? 5 : 8;
}

/** Gives older widgets (width in twelfths) a place on the 24-column grid; panels side by side are of one height. */
export function layout(ws: Widget[]): Widget[] {
  let x = 0, y = 0, row: Pos[] = [];
  const close = () => { const h = Math.max(0, ...row.map((p) => p.h)); row.forEach((p) => { p.h = h; }); y += h; x = 0; row = []; };
  const out = ws.map((w) => {
    if (w.pos) return w;
    const width = Math.min(24, (w.w || 6) * 2);
    if (x + width > 24) close();
    const pos = { x, y, w: width, h: rowsFor(w, width) };
    x += width; row.push(pos);
    return { ...w, pos };
  });
  close();
  return compact(out);
}

/** Moves panels up into free space and pushes overlapping ones down. */
export function compact(ws: Widget[], moved = -1): Widget[] {
  const order = ws.map((w, i) => i).sort((a, b) => {
    if (a === moved) return -1; if (b === moved) return 1;
    const pa = ws[a].pos!, pb = ws[b].pos!; return pa.y - pb.y || pa.x - pb.x;
  });
  const placed: Pos[] = [];
  const res = ws.slice();
  for (const i of order) {
    const p = { ...(ws[i].pos ?? { x: 0, y: 0, w: 12, h: 8 }) };
    if (i !== moved) while (p.y > 0 && !placed.some((q) => overlap({ ...p, y: p.y - 1 }, q))) p.y--;
    while (placed.some((q) => overlap(p, q))) p.y++;
    placed.push(p);
    res[i] = { ...ws[i], pos: p };
  }
  return res;
}
