"use client";
// Organisation theme: turns a few choices (accent, header, font, size,
// corners, density, light/dark) into the Carbon tokens the app is built on.
import { useEffect, useState } from "react";
import { appKey, tkey } from "./tenant";

export type Theme = {
  product?: string; org?: string; logo?: string; accent?: string; header?: string; font?: string;
  baseSize?: number; radius?: number; density?: string; mode?: string; footer?: string;
};
/** A look for some days (mourning, a celebration): both days included, YYYY-MM-DD. */
export type TimedTheme = { name: string; from: string; to: string; theme: Theme; grey?: boolean };
/** What the organisation looks like today. */
export type ThemeNow = Theme & { now?: TimedTheme };

export const FONTS = ["IBM Plex Sans Thai", "Sarabun", "Noto Sans Thai", "Prompt", "Kanit", "Bai Jamjuree", "Anuphan"];
export const PRESETS: { name: string; theme: Theme }[] = [
  { name: "IBM Carbon", theme: { accent: "#0f62fe", header: "#161616", font: "IBM Plex Sans Thai", radius: 0 } },
  { name: "Government blue", theme: { accent: "#00539c", header: "#00305e", font: "Sarabun", radius: 2 } },
  { name: "Organisation green", theme: { accent: "#1b7f3b", header: "#0e3f1d", font: "Noto Sans Thai", radius: 4 } },
  { name: "Institution purple", theme: { accent: "#6929c4", header: "#31135e", font: "Prompt", radius: 4 } },
  { name: "Local orange", theme: { accent: "#b45309", header: "#3b1d06", font: "Kanit", radius: 8 } },
];

// ---- colour maths (sRGB / WCAG 2.1)
const rgb = (h: string) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const hex = (c: number[]) => "#" + c.map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, "0")).join("");
const mix = (a: string, b: string, t: number) => { const x = rgb(a), y = rgb(b); return hex(x.map((v, i) => v + (y[i] - v) * t)); };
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
const GROUNDS = { light: ["#ffffff", "#f4f4f4"], dark: ["#161616", "#262626", "#393939"] };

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
  if (isHex(t.header)) Object.assign(v, { "--cds-shell-bg": t.header!, "--cm-shell-fg": onColor(t.header!), "--cm-shell-line": mix(t.header!, onColor(t.header!), 0.18), "--cds-shell-text": onColor(t.header!) === "#ffffff" ? "#e0e0e0" : "#161616", "--cds-shell-hover": mix(t.header!, onColor(t.header!), 0.12) });
  if (t.font) v["--font"] = `"${t.font}", "IBM Plex Sans Thai", "IBM Plex Sans", system-ui, sans-serif`;
  if (t.baseSize) v["--cm-base"] = `${t.baseSize}px`;
  if (t.radius !== undefined) v["--cm-radius"] = `${t.radius}px`;
  return v;
}

const prefersDark = () => typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: dark)").matches;
const store = {
  get: (k: string) => { try { return JSON.parse(localStorage.getItem(k) || "{}"); } catch { return {}; } },
  set: (k: string, v: object) => { try { localStorage.setItem(k, JSON.stringify(v)); } catch { /* storage blocked */ } },
};
const filled = (t?: Theme) => Object.fromEntries(Object.entries(t ?? {}).filter(([, v]) => v !== undefined && v !== ""));

/** The look of an app on top of that of the organisation, and what holds today on top of both. */
export const effective = (org: ThemeNow, app?: Theme): ThemeNow => ({ ...org, ...filled(app), ...filled(org.now?.theme) });

// ---- what a person set for themselves on this device
export type Look = { size?: 110 | 125; mode?: "light" | "dark" | "system" };
export const myLook = (): Look => store.get("cm.look");
export function setMyLook(l: Look) { store.set("cm.look", l); applyTheme(shown); subs.forEach((f) => f(current)); }

let shown: ThemeNow = {};
let plain = false; // drawing tools measure the screen themselves: no larger text there
export function usePlainSize(on: boolean) { useEffect(() => { if (plain !== on) { plain = on; applyTheme(shown); } }, [on]); }

/** Applies a theme to the whole page. */
export function applyTheme(t: ThemeNow) {
  shown = t;
  const root = document.documentElement, mine = myLook(), mode = mine.mode ?? t.mode;
  const dark = mode === "dark" || (mode === "system" && prefersDark());
  root.dataset.theme = dark ? "dark" : "light";
  root.dataset.density = t.density || "normal";
  root.toggleAttribute("data-grey", !!t.now?.grey);
  for (const k of Array.from(root.style)) if (k.startsWith("--cds-") || k.startsWith("--cm-") || k === "--font" || k === "--vh100") root.style.removeProperty(k);
  for (const [k, val] of Object.entries(themeVars(t, dark))) root.style.setProperty(k, val);
  const z = plain ? 1 : (mine.size ?? 100) / 100;
  root.style.setProperty("zoom", z === 1 ? "" : String(z));
  if (z !== 1) root.style.setProperty("--vh100", `calc(100vh / ${z})`);
}

let current: ThemeNow = {};
let asked = false;
const subs = new Set<(t: ThemeNow) => void>();
const KEY = () => tkey("cm.theme"), APPKEY = () => tkey(`cm.theme.${appKey()}`);

/** Loads the organisation theme once (cached for an instant first paint). */
export function useTheme(): ThemeNow {
  const [t, setT] = useState<ThemeNow>(current);
  useEffect(() => {
    subs.add(setT);
    if (!asked) {
      asked = true;
      setTheme(store.get(KEY()), false);
      fetch("/api/theme").then((r) => (r.ok ? r.json() : null)).then((x) => x && setTheme(x)).catch(() => {});
    } else setT(current);
    return () => { subs.delete(setT); };
  }, []);
  return t;
}

export function setTheme(t: ThemeNow, persist = true) {
  current = t;
  applyTheme(appKey() ? effective(t, store.get(APPKEY())) : effective(t));
  document.title = t.product || "Case Management";
  if (persist) store.set(KEY(), t);
  subs.forEach((f) => f(t));
}

/** Shows the look of an app and keeps it for the next first paint. */
export function applyAppTheme(org: ThemeNow, app?: Theme) { store.set(APPKEY(), app ?? {}); applyTheme(effective(org, app)); }
