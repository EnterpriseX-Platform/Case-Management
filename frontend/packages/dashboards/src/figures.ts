// How a figure is written: scale, unit, decimals, colours by limits and words
// for values - the same as dashnumber.go writes it in print and in Excel.
import { currentLang, locale, t } from "@lowcode/core/i18n";
import { amountText } from "@lowcode/core/numbers";
import { TONES } from "@lowcode/core/tones";
import type { NumberFormat as Chosen } from "./model.ts";

/** What the builder chose, and whether the figure is an amount: that is known only with the result. */
type NumberFormat = Chosen & { money?: boolean };

export const SCALES = [{ value: "", label: "As it is" }, { value: "thousand", label: "Thousands" }, { value: "million", label: "Millions" }];
/** The colours of limits; the order is that of the choice. */
export const LIMIT_COLORS = [
  { value: "red", label: "Red", css: "var(--status-bad)" }, { value: "amber", label: "Amber", css: "var(--status-warn)" },
  { value: "green", label: "Green", css: "var(--status-good)" }, { value: "blue", label: "Blue", css: "var(--series-1)" },
];
export const limitCss = (c?: string) => LIMIT_COLORS.find((x) => x.value === c)?.css;
/** The place of the colour a measure was given among the eight of the stages: by number or by word ("teal"). */
export const toneOf = (c?: string) => TONES.find((x) => x.value === c || x.label.toLowerCase() === c)?.value;
/** The same as a colour to draw with; undefined: it takes its turn among the colours of charts. */
export const toneCss = (c?: string) => { const n = toneOf(c); return n && `var(--fl-${n}-mark)`; };
export const scaleOf = (f?: NumberFormat) => (f?.scale === "thousand" ? 1e3 : f?.scale === "million" ? 1e6 : 1);

/** The unit with its scale: "million baht", "ล้านบาท". */
export const unitOf = (f?: NumberFormat) => [f?.scale ? t(f.scale) : "", f?.unit ?? ""].filter(Boolean).join(currentLang() === "th" ? "" : " ");
/** The highest limit that is reached gives the colour. */
export function colorOf(f: NumberFormat | undefined, v: number): string | undefined {
  let best: { from: number; color: string } | undefined;
  for (const l of f?.limits ?? []) if (v >= l.from && (!best || l.from >= best.from)) best = l;
  return best?.color;
}
export type Written = { text: string; unit?: string; color?: string; word?: boolean };
/** A figure in words, with the colour of its limit; the unit by itself. */
export function write(v: number, f?: NumberFormat, percent?: boolean): Written {
  const color = colorOf(f, v), word = f?.words?.find((w) => Math.abs(w.value - v) < 1e-9 && w.text);
  if (word) return { text: word.text, color, word: true };
  const n = f?.decimals ?? undefined, x = v / scaleOf(f);
  const text = n === undefined && f?.money && !percent ? amountText(x) : x.toLocaleString(locale(), n === undefined ? { maximumFractionDigits: 2 } : { minimumFractionDigits: n, maximumFractionDigits: n });
  return percent ? { text: text + "%", color } : { text, unit: unitOf(f) || undefined, color };
}
export const say = (v: number, f?: NumberFormat, percent?: boolean) => { const x = write(v, f, percent); return x.unit ? `${x.text} ${x.unit}` : x.text; };
/** Without colours and words: a target or a difference is not good or bad by itself. */
export const plainFormat = (f?: NumberFormat): NumberFormat | undefined => f && { ...f, limits: undefined, words: undefined };
/** A format that says nothing is none. */
export function tidy(f: Chosen): Chosen | undefined {
  const x: Chosen = { scale: f.scale || undefined, unit: f.unit || undefined, ...(f.unitEn ? { unitEn: f.unitEn } : {}), decimals: f.decimals, limits: f.limits?.length ? f.limits : undefined, words: f.words?.length ? f.words : undefined };
  return Object.values(x).some((v) => v !== undefined) ? x : undefined;
}
