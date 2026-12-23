"use client";
// Putting the site, or the app that is open, on the home screen of a device.
import { useEffect, useState } from "react";
import { cookieSession } from "./api";
import { tenant } from "./tenant";

type Offer = Event & { prompt: () => Promise<unknown> };
let offer: Offer | undefined;
const subs = new Set<() => void>();
const tell = () => subs.forEach((f) => f());
if (typeof window !== "undefined") {
  window.addEventListener("beforeinstallprompt", (e) => { e.preventDefault(); offer = e as Offer; tell(); });
  window.addEventListener("appinstalled", () => { offer = undefined; tell(); });
}

function link(rel: string, href: string, cookies?: boolean) {
  let l = document.head.querySelector<HTMLLinkElement>(`link[rel="${rel}"]`);
  if (l?.getAttribute("href") === href) return;
  l?.remove(); // browsers read a new element, not a changed one
  l = document.createElement("link");
  l.rel = rel;
  if (cookies) l.crossOrigin = "use-credentials";
  l.href = href;
  document.head.append(l);
}

/** Tells the browser what to install: the app that is open, else the whole site. */
export function setInstall(app: string | undefined, accent?: string, header?: string) {
  const base = tenant() ? `/${tenant()}` : ""; // the browser reads these itself, without the X-Tenant header
  link("manifest", base + (app && cookieSession() ? `/api/apps/${app}/manifest` : "/api/public/manifest"), true);
  link("apple-touch-icon", `${base}/api/public/icon?size=180&colour=${encodeURIComponent(accent || "#0f62fe")}`);
  let m = document.head.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (!m) { m = document.createElement("meta"); m.name = "theme-color"; document.head.append(m); }
  m.content = header || "#161616";
}

/** How this device installs it: the browser asks (go), by hand on an iPhone, or not at all. */
export function useInstall() {
  const [, set] = useState(0);
  useEffect(() => { const f = () => set((n) => n + 1); subs.add(f); f(); return () => { subs.delete(f); }; }, []);
  if (typeof window === "undefined" || window.matchMedia("(display-mode: standalone)").matches) return {};
  return { go: offer && (() => { const o = offer!; offer = undefined; tell(); o.prompt(); }), ios: /iPhone|iPad/.test(navigator.userAgent) };
}
