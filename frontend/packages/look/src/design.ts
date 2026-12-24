// How the parts of a page are drawn, beyond colours and type. Apps, their
// micro apps and the public pages have a design; the system's own pages never
// do. Every choice left out keeps the usual look. The words are those of
// checkDesign on the server; app/look.css draws them.
import { contrast, isHex, mix, onColor, readable } from "@lowcode/core/colour";
import type { Theme } from "./theme";

export type Design = {
  style?: string; ground?: string; surface?: string; ink?: string; /** a colour; "main": a deep shade of the main colour */ title?: string; link?: string; rail?: string;
  icons?: "off" | "on"; heading?: string; headingSize?: number; nav?: "side" | "rail" | "top"; /** a drawing beside the name, where there is no logo */ sign?: string; mark?: "bar" | "tint" | "fill"; head?: "plain" | "band"; /** what a page stands on */ sheet?: "parts" | "whole";
  button?: "corner" | "pill"; field?: "line" | "box" | "fill"; labels?: "top" | "side"; card?: "flat" | "line" | "shadow"; cardRadius?: number;
  table?: "head" | "lines" | "stripes"; gap?: "tight" | "normal" | "wide"; width?: "full" | "middle"; /** of forms that do not say it themselves */ form?: "sections" | "steps" | "aside"; charts?: string[];
  /** a stage or a coloured choice: on a tinted ground, or a dot before the word */ state?: "fill" | "dot"; /** of the eight colours of stages and choices; "" is the usual one */ states?: string[];
};

/** The choices with words, and what each one is called in the designer. */
export const CHOICES = {
  nav: { label: "Frame", of: [["side", "Bar and side menu"], ["rail", "Side menu, full height"], ["top", "Menu across the top"]] },
  form: { label: "Forms", of: [["sections", "One page in parts"], ["steps", "Step by step"], ["aside", "With a summary beside"]] },
  mark: { label: "Where one is in the menu", of: [["bar", "Line"], ["tint", "Tint"], ["fill", "Filled"]] },
  icons: { label: "Icons in the menu", of: [["off", "None"], ["on", "Shown"]] },
  head: { label: "Title of a page", of: [["plain", "Without a band"], ["band", "On a band"]] },
  sheet: { label: "Behind a page", of: [["parts", "Only its parts"], ["whole", "One sheet"]] },
  width: { label: "Width of a page", of: [["full", "Whole screen"], ["middle", "In the middle"]] },
  gap: { label: "Space", of: [["tight", "Tight"], ["normal", "Normal"], ["wide", "Wide"]] },
  button: { label: "Buttons", of: [["corner", "Like the corners"], ["pill", "Round ends"]] },
  field: { label: "Fields", of: [["line", "Line below"], ["box", "Box"], ["fill", "Tinted"]] },
  labels: { label: "Names of fields", of: [["top", "Above"], ["side", "At the left"]] },
  card: { label: "Cards", of: [["flat", "Flat"], ["line", "Outlined"], ["shadow", "With a shadow"]] },
  table: { label: "Tables", of: [["head", "Tinted head"], ["lines", "Lines only"], ["stripes", "Striped"]] },
  state: { label: "Stages and choices", of: [["fill", "Tinted ground"], ["dot", "Dot before the word"]] },
} as const;
export type Choice = keyof typeof CHOICES;

/** What a look brings besides the design; the logo and the footer stay. */
export const LOOK_KEYS = ["accent", "header", "font", "baseSize", "radius", "density", "mode", "design"] as const;
export type StartLook = { key: string; name: string; about: string; theme: Theme };
export const STARTS: StartLook[] = [
  { key: "carbon", name: "IBM Carbon", about: "Square, exact and quiet; blue only where one acts", theme: { accent: "#0f62fe", header: "#ffffff", font: "IBM Plex Sans Thai", radius: 0, density: "normal",
    design: { sheet: "parts", ground: "#f4f4f4", surface: "#ffffff", ink: "#161616", title: "#161616", icons: "on", nav: "side", mark: "bar", button: "corner", field: "line", card: "flat", cardRadius: 0, table: "head", headingSize: 28, form: "sections", charts: ["#0f62fe", "#198038", "#8a3ffc", "#b28600", "#9f1853"] } } },
  { key: "official", name: "Ministry", about: "Navy bar, lettering of official papers, ruled sheets", theme: { accent: "#1d4f91", header: "#14315c", font: "Sarabun", baseSize: 15, radius: 4, density: "normal",
    design: { sheet: "parts", ground: "#eef2f7", surface: "#ffffff", ink: "#12233f", title: "#14315c", icons: "off", nav: "side", mark: "tint", button: "corner", field: "box", card: "line", cardRadius: 4, table: "lines", headingSize: 26, form: "sections", charts: ["#1d4f91", "#b8690f", "#2a7d74", "#a83f5b", "#6b7c93"] } } },
  { key: "service", name: "Service counter", about: "Large letters, menu across the top, one thing at a time", theme: { accent: "#0b5394", header: "#ffffff", font: "Anuphan", baseSize: 16, radius: 8, density: "comfortable",
    design: { sheet: "parts", ground: "#ffffff", surface: "#ffffff", ink: "#1a1a1a", title: "#0b3a66", rail: "#0b5394", icons: "off", nav: "top", mark: "tint", head: "band", width: "middle", button: "corner", field: "box", card: "line", cardRadius: 8, table: "lines", gap: "wide", headingSize: 34, form: "steps", charts: ["#0b5394", "#b8560f", "#2b7a4b", "#8a3a75", "#5b6670"] } } },
  { key: "desk", name: "Office desk", about: "Deep teal menu from top to bottom, raised sheets", theme: { accent: "#0f766e", header: "#ffffff", font: "Noto Sans Thai", radius: 8, density: "normal",
    design: { sheet: "parts", ground: "#e9eff0", surface: "#ffffff", ink: "#15252b", rail: "#12313a", icons: "on", nav: "rail", mark: "fill", button: "corner", field: "fill", card: "shadow", cardRadius: 12, table: "stripes", headingSize: 24, form: "aside", charts: ["#0f766e", "#c2690c", "#3767a6", "#a23b52", "#64797f"] } } },
  { key: "compact", name: "Register", about: "White, hairlines, small letters: many rows on one screen", theme: { accent: "#1c1c20", header: "#ffffff", font: "Noto Sans Thai", baseSize: 13, radius: 4, density: "compact",
    design: { sheet: "parts", ground: "#ffffff", surface: "#ffffff", ink: "#1c1c20", title: "#1c1c20", link: "#2459d6", icons: "on", nav: "rail", mark: "tint", button: "corner", field: "box", card: "line", cardRadius: 4, table: "lines", gap: "tight", headingSize: 20, form: "sections", charts: ["#2459d6", "#c9650a", "#17805f", "#c43d7a", "#6b6b76"] } } },
  { key: "friendly", name: "Community", about: "Fresh green, round shapes, much room", theme: { accent: "#17694c", header: "#e3efe8", font: "Noto Sans Thai", baseSize: 15, radius: 14, density: "comfortable",
    design: { sheet: "parts", ground: "#edf4f0", surface: "#ffffff", ink: "#16302a", title: "#17503c", rail: "#edf4f0", icons: "on", nav: "side", mark: "fill", button: "pill", field: "box", card: "flat", cardRadius: 20, table: "lines", gap: "wide", heading: "Bai Jamjuree", headingSize: 30, form: "steps", charts: ["#17694c", "#b87a0e", "#3a78a8", "#b1503f", "#6f8579"] } } },
  { key: "institute", name: "Institute", about: "Plum bar and strong headings, menu in one line", theme: { accent: "#8d2b6b", header: "#3d1433", font: "Sarabun", baseSize: 15, radius: 10, density: "normal",
    design: { sheet: "parts", ground: "#f6f4f7", surface: "#ffffff", ink: "#2a1a27", title: "#3d1433", rail: "#ffffff", icons: "on", nav: "top", mark: "bar", width: "middle", button: "pill", field: "box", card: "line", cardRadius: 12, table: "head", heading: "Kanit", headingSize: 30, form: "aside", charts: ["#8d2b6b", "#2f6fb0", "#b0720b", "#2f7d62", "#77708a"] } } },
  { key: "night", name: "Control room", about: "Dark all over, bright figures: for screens that are watched", theme: { accent: "#22b8cf", header: "#0d1318", font: "Prompt", radius: 6, density: "compact",
    design: { sheet: "parts", ground: "#11181e", surface: "#1a242c", ink: "#eaf0f3", title: "#ffffff", link: "#66d9e8", rail: "#0d1318", icons: "on", nav: "rail", mark: "tint", button: "corner", field: "box", card: "line", cardRadius: 6, table: "lines", headingSize: 24, form: "sections", charts: ["#3bc9db", "#ffa94d", "#b197fc", "#69db7c", "#ff8787"] } } },
];

/** What everything stands on: the shapes and the spacing of a modern official
    system, in the Carbon colours. An organisation, an app or a micro app says
    only what it wants otherwise. */
export const BASE: Theme = { font: "Prompt", radius: 8, design: { title: "main", icons: "on", mark: "fill", sheet: "whole", button: "corner", field: "box", card: "line", cardRadius: 8, table: "head", headingSize: 20 } };

/** An app is no page of the platform: the black bar of the platform is not put
    on it. Its bar is light until it says otherwise; a colour an organisation
    chose for itself stays. */
export const appBase = (org?: Theme): Theme => {
  const h = org?.header, c = isHex(h) ? [1, 3, 5].map((i) => parseInt(h!.slice(i, i + 2), 16)) : [];
  return c.length && (Math.max(...c) - Math.min(...c) > 8 || Math.max(...c) > 96) ? {} : { header: "#ffffff" };
};

/** One look on top of another: what the upper one says wins, part by part. */
export function over(under: Theme | undefined, upper: Theme | undefined): Theme {
  const some = (x?: object) => Object.fromEntries(Object.entries(x ?? {}).filter(([, v]) => v !== undefined && v !== ""));
  const d: Record<string, unknown> = { ...some(under?.design), ...some(upper?.design) };
  if (upper?.design?.style && !upper.design.sheet) d.sheet = "parts"; // a ready-made style taken before there was this choice
  return { ...some(under), ...some(upper), design: Object.keys(d).length ? d : undefined } as Theme;
}

const SOFT = { light: { ground: "#f4f4f4", surface: "#ffffff", ink: "#161616" }, dark: { ground: "#161616", surface: "#262626", ink: "#f4f4f4" } };
export const isDark = (c: string) => contrast(c, "#ffffff") > contrast(c, "#000000");
/** A line or a small shape has to stand out 3 : 1 from what is around it. */
const seen = (c: string, on: string, to: string) => { let x = c; for (let i = 1; i <= 20 && contrast(x, on) < 3; i++) x = mix(c, to, i * 0.05); return x; };

/** A tint of c on the ground, paler where the text on it could not be read. */
const tintOf = (c: string, on: string, strength: number, text: string) => { let x = mix(on, c, strength); for (let i = 1; i <= 10 && contrast(text, x) < 4.5; i++) x = mix(on, c, strength * (1 - i / 10)); return x; };

/** The colours a page has: at night the chosen light ones are not used. */
export function paper(d: Design | undefined, dark: boolean) {
  const base = SOFT[dark ? "dark" : "light"], own = (c?: string, usual = "") => (isHex(c) ? c! : usual);
  if (dark) return base;
  const surface = own(d?.surface, base.surface), night = isDark(surface), asked = own(d?.ground, base.ground);
  // headings stand on the ground, answers on the cards: one text colour has to do for both
  let ground = asked;
  for (let i = 1; i <= 10 && contrast(night ? "#ffffff" : "#000000", ground) < 6; i++) ground = mix(asked, surface, i / 10);
  return { ground, surface, ink: readable(own(d?.ink, night ? "#f4f4f4" : base.ink), [surface, ground], night) };
}

/** The same look on white paper: colours of a page that is dark by itself are left out. */
export const forPaper = <T extends Theme>(t: T): T => (t.design && isDark(paper(t.design, false).surface)
  ? { ...t, design: { ...t.design, ground: undefined, surface: undefined, ink: undefined, title: undefined, link: undefined, charts: undefined, states: undefined } } : t);

/** CSS custom properties of a design; colours that cannot be read are moved until they can. */
export function designVars(t: Theme, dark: boolean): Record<string, string> {
  const d = t.design;
  if (!d) return {};
  const { ground, surface, ink } = paper(d, dark), night = isDark(surface), v: Record<string, string> = {};
  const accent = isHex(t.accent) ? (night ? mix(t.accent!, "#ffffff", 0.25) : t.accent!) : night ? "#4589ff" : "#0f62fe";
  if (dark || d.ground || d.surface || d.ink) Object.assign(v, {
    "--cds-background": ground, "--cds-layer-01": surface, "--cds-layer-02": mix(surface, ink, 0.035), "--cds-layer-accent-01": mix(surface, ink, 0.05),
    "--cds-layer-hover": mix(surface, ink, 0.05), "--cds-layer-selected": mix(surface, ink, 0.09), "--cds-field": surface, "--cds-field-02": mix(surface, ink, 0.035),
    "--cds-border-subtle": mix(surface, ink, 0.13), "--cds-border-strong": seen(mix(surface, ink, 0.45), surface, ink),
    "--cds-text-primary": ink, "--cds-text-secondary": readable(mix(ink, surface, 0.3), [surface, ground, mix(surface, ink, 0.09)], night), "--cds-text-placeholder": readable(mix(ink, surface, 0.42), [surface], night),
  });
  const strength = night ? 0.22 : 0.12, chosen = isHex(d.link) && !dark ? d.link! : accent;
  const link = readable(chosen, [surface, ground, mix(surface, chosen, strength)], night);
  Object.assign(v, {
    "--cds-highlight": tintOf(chosen, surface, strength, link), "--cds-link": link, "--cds-focus": link,
    "--cm-title": d.title === "main" ? readable(night ? accent : mix(accent, "#000000", 0.4), [surface, ground], night) : isHex(d.title) && !dark ? readable(d.title!, [surface, ground], night) : ink,
    "--cm-shade": night ? "rgba(0,0,0,.5)" : "color-mix(in srgb, " + ink + " 14%, transparent)",
  });
  if (isHex(d.rail) || d.mark || d.nav) {
    const rail = isHex(d.rail) && !dark ? d.rail! : surface, fg = onColor(rail) === "#ffffff" ? "#ffffff" : ink, deep = isDark(rail);
    // the filled mark takes the main colour, unless it would vanish in the menu
    const fill = contrast(accent, rail) >= 1.6 ? accent : mix(rail, fg, 0.2);
    Object.assign(v, {
      "--cm-rail": rail, "--cm-rail-fg": readable(mix(fg, rail, 0.22), [rail], deep), "--cm-rail-in": fg, "--cm-rail-hover": mix(rail, fg, 0.07), "--cm-rail-line": mix(rail, fg, 0.13),
      "--cm-rail-tint": deep ? mix(rail, fg, 0.16) : mix(isHex(d.link) ? d.link! : accent, rail, 0.86), "--cm-rail-fill": fill, "--cm-rail-on": onColor(fill),
    });
    const on = deep ? fg : readable(link, [v["--cm-rail-tint"], rail]);
    v["--cm-rail-tint"] = tintOf(deep ? fg : isHex(d.link) ? d.link! : accent, rail, deep ? 0.16 : 0.14, on);
    v["--cm-rail-tinted"] = on;
  }
  if (d.heading) v["--cm-hfont"] = `"${d.heading}", var(--font)`;
  if (d.headingSize) v["--cm-h1"] = `${d.headingSize}px`;
  if (d.cardRadius !== undefined) v["--cm-card-r"] = `${d.cardRadius}px`;
  (d.charts ?? []).slice(0, 5).forEach((c, i) => { if (isHex(c)) v[`--series-${i + 1}`] = seen(c, surface, ink); });
  // a stage or a choice in a colour of its own: its ground, the text on it, and a dot or a line on the page
  (d.states ?? []).slice(0, 8).forEach((c, i) => {
    if (!isHex(c)) return;
    const on = mix(surface, c, night ? 0.3 : 0.14);
    Object.assign(v, { [`--fl-${i + 1}`]: on, [`--fl-${i + 1}-ink`]: readable(c, [on], night), [`--fl-${i + 1}-mark`]: readable(c, [surface], night) });
  });
  return v;
}

/** The attributes of the page look.css goes by. */
export const designMarks = (d?: Design): Record<string, string> => (d ? Object.fromEntries([["look", d.style || "own"], ...(Object.keys(CHOICES) as Choice[]).filter((k) => d[k]).map((k) => [k, d[k] as string])]) : {});

/** What a person would trip over, in words; the page itself is kept readable. */
export function remarks(t: Theme): string[] {
  const d = t.design ?? {}, p = paper(d, false), out: string[] = [];
  if (isHex(d.ground) && p.ground !== d.ground!.toLowerCase()) out.push("Text cannot be read both on this ground and on the cards: a ground nearer to the cards is shown.");
  if (isHex(d.ink) && p.ink !== d.ink!.toLowerCase()) out.push("The text colour is too pale on this ground: a darker one is shown.");
  if (isHex(t.accent) && readable(t.accent!, [p.surface, p.ground], isDark(p.surface)) !== t.accent) out.push("The main colour is too pale for links: a stronger shade is shown there.");
  if (isHex(d.link) && readable(d.link!, [p.surface, p.ground], isDark(p.surface)) !== d.link) out.push("The link colour is too pale: a stronger shade is shown.");
  const cs = (d.charts ?? []).filter(isHex);
  if (cs.some((a, i) => cs.some((b, j) => j > i && contrast(a, b) < 1.12 && near(a, b)))) out.push("Two chart colours look alike.");
  return out;
}
const near = (a: string, b: string) => [1, 3, 5].reduce((n, i) => n + Math.abs(parseInt(a.slice(i, i + 2), 16) - parseInt(b.slice(i, i + 2), 16)), 0) < 70;
