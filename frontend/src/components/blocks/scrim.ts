// White words over a picture: how dark the layer between them has to be so
// that they can be read everywhere on it (4.5 : 1, WCAG 2.1).
export const SCRIM = [12, 18, 28] as const;
const lin = (v: number) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4; };
/** Contrast of white with a pixel under a layer of SCRIM. */
export const under = (px: readonly number[], a: number) => { const [r, g, b] = SCRIM.map((s, i) => lin(px[i] * (1 - a) + s * a)); return 1.05 / (0.2126 * r + 0.7152 * g + 0.0722 * b + 0.05); };
/** px: red, green, blue, alpha of many points, one after the other. Two in a hundred may be brighter: a lamp, not a sky. */
export function scrimFor(px: ArrayLike<number>, want = 4.5): number {
  const all: number[][] = [];
  for (let i = 0; i + 3 < px.length; i += 4) all.push([px[i], px[i + 1], px[i + 2]]);
  if (!all.length) return 0.8;
  const worst = all.sort((a, b) => under(a, 0) - under(b, 0))[Math.floor(all.length * 0.02)];
  for (let a = 0.3; a < 0.9; a += 0.05) if (under(worst, a) >= want) return Math.round(a * 100) / 100;
  return 0.9;
}
