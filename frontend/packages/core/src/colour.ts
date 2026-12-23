// Colour maths (sRGB / WCAG 2.1).
const rgb = (h: string) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const hex = (c: number[]) => "#" + c.map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, "0")).join("");
export const mix = (a: string, b: string, t: number) => { const x = rgb(a), y = rgb(b); return hex(x.map((v, i) => v + (y[i] - v) * t)); };
const lum = (h: string) => { const [r, g, b] = rgb(h).map((v) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
export const contrast = (a: string, b: string) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
export const isHex = (s?: string) => !!s && /^#[0-9a-f]{6}$/i.test(s);
/** White or black, whichever can be read on the colour (one of the two always can). */
export const onColor = (bg: string) => (contrast(bg, "#ffffff") >= 4.5 ? "#ffffff" : contrast(bg, "#161616") >= 4.5 ? "#161616" : "#000000");
/** The colour, made darker (on light) or lighter (on dark) until text in it can be read on every ground given. */
export function readable(c: string, grounds: string[], dark = false) {
  let x = c;
  for (let i = 1; i <= 25 && grounds.some((g) => contrast(x, g) < 4.5); i++) x = mix(c, dark ? "#ffffff" : "#000000", i * 0.04);
  return x;
}
