// The lines of a read-only drawing: from the right side of one step to the left
// side of the next, straight down or up within a column, and underneath what
// stands between when the way goes back.
export type Spot = { id: string; kind: string; x: number; y: number; w: number; h: number };
export type Way = { d: string; lx: number; ly: number; back: boolean };

const mid = (n: Spot) => n.x + n.w / 2;

export function edgePath(a: Spot, b: Spot, all: Spot[]): Way {
  const on = a.kind === "boundary";
  const ax = on ? mid(a) : a.x + a.w, ay = on ? a.y + a.h : a.y + a.h / 2;
  const bx = b.x, by = b.y + b.h / 2;
  if (on) {
    if (b.y > ay + 10) { // target below: drop into its top
      const tx = Math.min(Math.max(ax, b.x + 24), b.x + b.w - 24);
      return { d: `M${ax},${ay} C ${ax},${(ay + b.y) / 2} ${tx},${(ay + b.y) / 2} ${tx},${b.y - 4}`, lx: ax + 8, ly: (ay + b.y) / 2, back: false };
    }
    return { d: `M${ax},${ay} C ${ax},${by} ${bx - 50},${by} ${bx - 4},${by}`, lx: ax + 8, ly: (ay + by) / 2, back: false };
  }
  if (a.id !== b.id && Math.abs(mid(a) - mid(b)) < 12) {
    const down = b.y > a.y, from = down ? a.y + a.h : a.y, to = down ? b.y - 4 : b.y + b.h + 4, x = mid(b);
    const between = all.some((n) => n.id !== a.id && n.id !== b.id && n.kind !== "boundary" && n.x < x + 4 && n.x + n.w > x - 4 && n.y < Math.max(from, to) && n.y + n.h > Math.min(from, to));
    if (!between && Math.abs(to - from) > 8) return { d: `M${mid(a)},${from} L ${x},${to}`, lx: x + 8, ly: (from + to) / 2 - 7, back: false };
  }
  if (bx < ax - 10) {
    const sx = mid(a), tx = mid(b);
    const under = all.filter((n) => n.x < Math.max(sx, tx) + 40 && n.x + n.w > Math.min(sx, tx) - 40);
    const y = Math.max(...under.map((n) => n.y + n.h)) + 26;
    return { d: `M${sx},${a.y + a.h} C ${sx},${y} ${sx},${y} ${sx - 30},${y} L ${tx + 30},${y} C ${tx},${y} ${tx},${y} ${tx},${b.y + b.h + 4}`, lx: (sx + tx) / 2, ly: y - 7, back: true };
  }
  const c = Math.max(24, (bx - ax) / 2);
  return { d: `M${ax},${ay} C ${ax + c},${ay} ${bx - c},${by} ${bx - 4},${by}`, lx: ax + 8, ly: (ay === by ? ay : ay + (by - ay) * 0.15) - 6, back: false };
}

/** How much a drawing moves right so that the words under its marks are not cut off at the left. */
export function room(marks: { mid: number; name: string }[], pad: number): number {
  // vowels and tones above and below a letter take no width of their own
  const wide = (s: string) => s.replace(/[\u0E31\u0E34-\u0E3A\u0E47-\u0E4E]/g, "").length * 7;
  return Math.max(0, ...marks.map((m) => pad + wide(m.name) / 2 - m.mid));
}
