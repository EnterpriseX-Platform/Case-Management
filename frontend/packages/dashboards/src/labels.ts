// Room for the labels of a chart.

/** About how wide a text is drawn, in pixels; Thai vowels and tones above and below a letter take no room. */
export const wide = (s: string, size = 12) => Math.ceil(Array.from(s.replace(/[\u0E31\u0E34-\u0E3A\u0E47-\u0E4E]/g, "")).length * size * 0.58);
/** Labels at the end of lines, moved apart until none covers another; the order from top to bottom stays. */
export function apart(ys: number[], gap: number, low: number, high: number): number[] {
  const order = ys.map((_, i) => i).sort((a, b) => ys[a] - ys[b]), out = ys.slice();
  order.forEach((i, n) => { out[i] = Math.max(n ? out[order[n - 1]] + gap : low, out[i]); });
  for (let n = order.length - 1; n >= 0; n--) out[order[n]] = Math.min(n === order.length - 1 ? high : out[order[n + 1]] - gap, out[order[n]]);
  return out;
}
