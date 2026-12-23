// The few big choices of the look designer. Each one sets several of the small
// ones together, so that what was chosen fits; what cannot be read is mended
// when the look is drawn (design.ts).
import { contrast, isHex, mix } from "@lowcode/core/colour";
import { isDark, over, paper } from "./design.ts";
import type { Theme } from "./theme";

/** Main colours to start from; any other can be chosen too. */
export const COLOURS = ["#0f62fe", "#1d4f91", "#007d79", "#1b7f3b", "#5e6b14", "#8a5a00", "#b3262d", "#9f1853", "#6929c4", "#30343b"];
export type Mood = "light" | "colour" | "dark" | "night";
export const MOODS: { key: Mood; label: string }[] = [{ key: "light", label: "Light" }, { key: "colour", label: "Coloured bar" }, { key: "dark", label: "Dark menu" }, { key: "night", label: "Dark all over" }];
export const TYPES: { key: string; about: string; font: string; heading: string }[] = [
  { key: "plex", about: "Exact and plain", font: "IBM Plex Sans Thai", heading: "IBM Plex Sans Thai" }, { key: "prompt", about: "Round and modern", font: "Prompt", heading: "Prompt" },
  { key: "sarabun", about: "Like an official letter", font: "Sarabun", heading: "Sarabun" }, { key: "anuphan", about: "Light and open", font: "Anuphan", heading: "Anuphan" },
  { key: "bai", about: "Headings with an edge", font: "Noto Sans Thai", heading: "Bai Jamjuree" }, { key: "kanit", about: "Strong headings", font: "Sarabun", heading: "Kanit" },
];
export const CORNERS = [{ key: "square", label: "Square", radius: 0, card: 0 }, { key: "slight", label: "Slight", radius: 4, card: 4 }, { key: "soft", label: "Soft", radius: 8, card: 12 }, { key: "round", label: "Rounded", radius: 14, card: 20 }] as const;
export const ROOM = [{ key: "tight", label: "Much on one page", density: "compact" }, { key: "normal", label: "Normal", density: "normal" }, { key: "wide", label: "Much room", density: "comfortable" }] as const;

const accentOf = (t: Theme) => (isHex(t.accent) ? t.accent! : "#0f62fe");
const spread = (c: string) => { const x = [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16)); return Math.max(...x) - Math.min(...x); };
const apart = (a: string, b: string) => Math.hypot(...[1, 3, 5].map((i) => parseInt(a.slice(i, i + 2), 16) - parseInt(b.slice(i, i + 2), 16)));
const POOL = ["#0f62fe", "#b8560f", "#198038", "#9f1853", "#6929c4", "#b28600", "#007d79", "#d12771", "#5b6670"];

/** Colours of charts that go with the main one: the main one first, then those furthest from what is there. */
export function chartsFor(accent: string): string[] {
  const out = [contrast(accent, "#ffffff") >= 3 ? accent : mix(accent, "#000000", 0.35)];
  while (out.length < 5) out.push(POOL.filter((c) => !out.includes(c)).sort((a, b) => Math.min(...out.map((o) => apart(o, b))) - Math.min(...out.map((o) => apart(o, a))))[0]);
  return out;
}

export function moodOf(t: Theme): Mood {
  if (t.mode === "dark" || isDark(paper(t.design, false).surface)) return "night";
  if (isHex(t.design?.rail) && isDark(t.design!.rail!) && t.design?.nav !== "top") return "dark";
  return isHex(t.header) && isDark(t.header!) ? "colour" : "light";
}
/** Bar, menu and page light or dark together. all: the look as it is shown now; the answer is what changes. */
export function withMood(all: Theme, m: Mood): Theme {
  const ac = accentOf(all), deep = mix(ac, "#0b1116", 0.74), bar = mix(ac, "#000000", 0.38);
  // a look that was dark by itself gets light sheets again
  const day = isDark(paper(all.design, false).surface) ? { ground: mix(ac, "#ffffff", 0.94), surface: "#ffffff", ink: "#161616", title: "main", link: ac } : {};
  if (m === "night") return { mode: "light", header: mix(ac, "#090d11", 0.9), design: { ground: mix(ac, "#0e1318", 0.93), surface: mix(ac, "#1b232a", 0.92), ink: "#edf1f4", title: "#ffffff", rail: mix(ac, "#090d11", 0.9), link: mix(ac, "#ffffff", 0.5) } };
  return { mode: "light", header: m === "colour" ? bar : "#ffffff", design: { ...day, rail: m === "dark" ? deep : "#ffffff" } };
}

/** Another main colour, and what was made from the old one with it. */
export function withColour(all: Theme, accent: string): Theme {
  const d = all.design ?? {}, m = moodOf(all), next = { ...all, accent, design: { ...d, link: accent, title: "main", charts: chartsFor(accent) } };
  const x = over(m === "light" ? {} : withMood(next, m), { accent, design: { charts: next.design.charts } });
  if (m === "night") return x;
  // the ground had a breath of the old colour: now of the new one; a grey or white one stays
  const ground = isHex(d.ground) && spread(d.ground!) > 3 ? mix(accent, "#ffffff", 0.94) : undefined;
  return over(x, { header: m === "light" && isHex(all.header) && spread(all.header!) > 3 ? mix(accent, "#ffffff", 0.9) : undefined,
    design: { link: accent, title: "main", ground, ink: isHex(d.ink) && spread(d.ink!) > 3 ? mix(accent, "#101010", 0.86) : undefined, rail: m === "light" && isHex(d.rail) && spread(d.rail!) > 3 ? ground : undefined } });
}

export const typeOf = (t: Theme) => TYPES.find((x) => x.font === t.font && x.heading === (t.design?.heading ?? t.font))?.key;
export const withType = (key: string): Theme => { const x = TYPES.find((y) => y.key === key)!; return { font: x.font, design: { heading: x.heading } }; };
export const cornersOf = (t: Theme) => (t.design?.button === "pill" && (t.radius ?? 0) > 8 ? "round" : CORNERS.find((x) => x.radius === (t.radius ?? 0) && x.card === (t.design?.cardRadius ?? t.radius ?? 0))?.key);
export const withCorners = (key: string): Theme => { const x = CORNERS.find((y) => y.key === key)!; return { radius: x.radius, design: { cardRadius: x.card, button: key === "round" ? "pill" : "corner" } }; };
export const roomOf = (t: Theme) => ROOM.find((x) => x.key === (t.design?.gap ?? "normal") && x.density === (t.density ?? "normal"))?.key;
export const withRoom = (key: string): Theme => { const x = ROOM.find((y) => y.key === key)!; return { density: x.density, design: { gap: x.key } }; };
