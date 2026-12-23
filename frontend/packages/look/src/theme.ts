"use client";
// Organisation theme: turns a few choices (accent, header, font, size,
// corners, density, light/dark) into the Carbon tokens the app is built on.
import { useEffect, useState } from "react";
import { isHex, mix, onColor, readable } from "@lowcode/core/colour";
import { appBase, BASE, type Design, designMarks, designVars, forPaper, isDark, over, paper } from "./design";
import { ask, host } from "@lowcode/core/host";

export { contrast, isHex, onColor, readable } from "@lowcode/core/colour";

export type Theme = {
  product?: string; org?: string; logo?: string; accent?: string; header?: string; font?: string;
  baseSize?: number; radius?: number; density?: string; mode?: string; footer?: string;
  /** Apps, micro apps and the pages for everyone only. */ design?: Design;
};
/** A look for some days (mourning, a celebration): both days included, YYYY-MM-DD. */
export type TimedTheme = { name: string; from: string; to: string; theme: Theme; grey?: boolean };
/** What the organisation looks like today. */
export type ThemeNow = Theme & { now?: TimedTheme; /** what the pages for everyone have of their own */ portal?: Theme };

export const FONTS = ["IBM Plex Sans Thai", "Sarabun", "Noto Sans Thai", "Prompt", "Kanit", "Bai Jamjuree", "Anuphan"];
export const PRESETS: { name: string; theme: Theme }[] = [
  { name: "Usual", theme: { accent: "#0f62fe", header: "#161616", font: "Prompt", radius: 8 } },
  { name: "IBM Carbon", theme: { accent: "#0f62fe", header: "#161616", font: "IBM Plex Sans Thai", radius: 0 } },
  { name: "Government blue", theme: { accent: "#00539c", header: "#00305e", font: "Sarabun", radius: 2 } },
  { name: "Organisation green", theme: { accent: "#1b7f3b", header: "#0e3f1d", font: "Noto Sans Thai", radius: 4 } },
  { name: "Institution purple", theme: { accent: "#6929c4", header: "#31135e", font: "Prompt", radius: 4 } },
  { name: "Local orange", theme: { accent: "#b45309", header: "#3b1d06", font: "Kanit", radius: 8 } },
];

const GROUNDS = { light: ["#ffffff", "#f4f4f4"], dark: ["#161616", "#262626", "#393939"] };

/** The colour of the bar: at night a light one gives way to a dark one. */
export const barOf = (t: Theme, dark = false) => (!isHex(t.header) ? "#161616" : dark && !isDark(t.header!) ? "#262626" : t.header!);

/** CSS custom properties for a theme (empty values keep the defaults). */
export function themeVars(t: Theme, dark = false): Record<string, string> {
  const v: Record<string, string> = {};
  if (isHex(t.accent)) {
    const a = dark ? mix(t.accent!, "#ffffff", 0.25) : t.accent!, text = readable(a, GROUNDS[dark ? "dark" : "light"], dark);
    Object.assign(v, {
      "--cds-interactive": a, "--cds-link": text, "--cds-focus": text,
      "--cds-button-primary-hover": mix(a, "#000000", 0.12), "--cds-button-primary-active": mix(a, "#000000", 0.35),
      "--cds-highlight": mix(a, dark ? "#161616" : "#ffffff", 0.82), "--cds-text-on-color": onColor(a),
    });
  }
  if (isHex(t.header)) {
    const bar = barOf(t, dark), fg = onColor(bar);
    Object.assign(v, { "--cds-shell-bg": bar, "--cm-shell-fg": fg, "--cm-shell-line": mix(bar, fg, 0.14), "--cds-shell-text": fg === "#ffffff" ? "#e0e0e0" : "#161616", "--cds-shell-hover": mix(bar, fg, fg === "#ffffff" ? 0.14 : 0.07) });
  }
  if (t.font) v["--font"] = `"${t.font}", "IBM Plex Sans Thai", "IBM Plex Sans", system-ui, sans-serif`;
  if (t.baseSize) v["--cm-base"] = `${t.baseSize}px`;
  if (t.radius !== undefined) v["--cm-radius"] = `${t.radius}px`;
  return Object.assign(v, designVars(t, dark));
}

const prefersDark = () => typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: dark)").matches;
const store = {
  get: (k: string) => { try { return JSON.parse(localStorage.getItem(k) || "{}"); } catch { return {}; } },
  set: (k: string, v: object) => { try { localStorage.setItem(k, JSON.stringify(v)); } catch { /* storage blocked */ } },
};

/** The look of an app (and of a micro app in it) on top of that of the organisation, and what holds today on top of all. */
export const effective = (org: ThemeNow, ...own: (Theme | undefined)[]): ThemeNow => ({ ...[...own, org.now?.theme].reduce<Theme>((a, b) => over(a, b), over(BASE, { ...org, design: undefined })), now: org.now });

// ---- what a person set for themselves on this device
export type Look = { size?: 110 | 125; mode?: "light" | "dark" | "system" };
export const myLook = (): Look => store.get("cm.look");
export function setMyLook(l: Look) { store.set("cm.look", l); applyTheme(shown); subs.forEach((f) => f(current)); }

let shown: ThemeNow = {};
let plain = false; // drawing tools measure the screen themselves: no larger text there
export function usePlainSize(on: boolean) { useEffect(() => { if (plain !== on) { plain = on; applyTheme(shown); } }, [on]); }

let printing = false; // paper is white: a dark page prints in its light colours

const watching = new Set<(t: ThemeNow) => void>();
/** The look the page has now, with that of the app and with what a designer is trying out. */
export function useShown(): ThemeNow {
  const [t, setT] = useState(shown);
  useEffect(() => { setT(shown); watching.add(setT); return () => { watching.delete(setT); }; }, []);
  return t;
}

/** Applies a theme to the whole page. */
export function applyTheme(t: ThemeNow) {
  shown = t;
  watching.forEach((f) => f(t));
  if (printing) t = forPaper(t);
  const root = document.documentElement, mine = myLook(), mode = mine.mode ?? t.mode;
  const dark = !printing && (mode === "dark" || (mode === "system" && prefersDark()));
  root.dataset.theme = dark || (t.design && isDark(paper(t.design, false).surface)) ? "dark" : "light";
  root.dataset.bar = isDark(barOf(t, dark)) ? "dark" : "light";
  root.dataset.density = t.density || "normal";
  root.toggleAttribute("data-grey", !!t.now?.grey);
  for (const k of Object.keys(root.dataset)) if (k.startsWith("lk")) delete root.dataset[k];
  for (const [k, w] of Object.entries(designMarks(t.design))) root.dataset["lk" + k[0].toUpperCase() + k.slice(1)] = w;
  for (const k of Array.from(root.style)) if (k.startsWith("--cds-") || k.startsWith("--cm-") || k.startsWith("--series-") || k === "--font" || k === "--vh100") root.style.removeProperty(k);
  const vars = themeVars(t, dark);
  for (const [k, val] of Object.entries(vars)) root.style.setProperty(k, val);
  root.dataset.rail = isDark(vars["--cm-rail"] ?? "#ffffff") ? "dark" : "light";
  const z = plain ? 1 : (mine.size ?? 100) / 100;
  root.style.setProperty("zoom", z === 1 ? "" : String(z));
  if (z !== 1) root.style.setProperty("--vh100", `calc(100vh / ${z})`);
}

if (typeof window !== "undefined") {
  window.addEventListener("beforeprint", () => { if (document.documentElement.dataset.theme === "dark") { printing = true; applyTheme(shown); } });
  window.addEventListener("afterprint", () => { if (printing) { printing = false; applyTheme(shown); } });
}

let current: ThemeNow = {};
let own: (Theme | undefined)[] = []; // of the app, or of the pages for everyone, now shown
let asked = false;
const subs = new Set<(t: ThemeNow) => void>();
const KEY = () => ask<() => string>("look:key")?.() ?? "cm.theme", part = () => host().space?.() ?? "", APPKEY = () => `${KEY()}#${part()}`;

/** Loads the organisation theme once (cached for an instant first paint). */
export function useTheme(): ThemeNow {
  const [t, setT] = useState<ThemeNow>(current);
  useEffect(() => {
    subs.add(setT);
    if (!asked) {
      asked = true;
      setTheme(store.get(KEY()), false);
      Promise.resolve(ask<() => Promise<ThemeNow | null>>("look:theme")?.() ?? null).then((x) => x && setTheme(x)).catch(() => {});
    } else setT(current);
    return () => { subs.delete(setT); };
  }, []);
  return t;
}

export function setTheme(t: ThemeNow, persist = true) {
  current = t;
  applyTheme(effective(t, ...(tried ?? (own.length ? own : part() ? [store.get(APPKEY())] : []))));
  if (t.product) document.title = t.product;
  if (persist) store.set(KEY(), t);
  subs.forEach((f) => f(t));
}

/** Shows a look of its own on top of the organisation's: an app and the micro app in it, or the pages for everyone. Nothing: the usual look. */
export function applyOwn(org: ThemeNow, ...looks: (Theme | undefined)[]) {
  own = looks;
  applyTheme(effective(org, ...(tried ?? looks)));
}
/** The same for an app; its look is kept for the next first paint. */
export function applyAppTheme(org: ThemeNow, app?: Theme, part?: Theme) { const x = over(appBase(org), app); store.set(APPKEY(), x); applyOwn(org, x, part); }

// ---- the designer shows a page in a frame and tells it the look being made
let tried: Theme[] | undefined;
export const inDesigner = () => typeof window !== "undefined" && window.parent !== window && window.name.startsWith("cm-draft:");
if (typeof window !== "undefined" && inDesigner()) {
  window.addEventListener("message", (e) => {
    if (e.origin !== location.origin || e.source !== window.parent || !Array.isArray(e.data?.cmLook)) return;
    tried = e.data.cmLook as Theme[];
    applyTheme(effective(current, ...tried));
  });
  window.parent.postMessage({ cmLookPlease: true }, location.origin);
}
