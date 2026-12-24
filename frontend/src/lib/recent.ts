// The pages a person went to last, on this device only: nothing of it is sent.
import { toIds } from "./href.ts";

export type Recent = { href: string; label: string; area: string; at: string };
const at = (org: string, me: string) => `cm.recent.${org}.${me}`;

/** The list with one more visit: the newest first, each page once, at most eight. */
export const withVisit = (list: Recent[], v: Recent): Recent[] => [v, ...list.filter((x) => toIds(x.href) !== toIds(v.href))].slice(0, 8);
/** The same page kept under its name and under its id is one page: the newer visit stays. */
const once = (list: Recent[]): Recent[] => { const seen = new Set<string>(); return list.map((x) => ({ ...x, href: toIds(x.href) })).filter((x) => !seen.has(x.href) && !!seen.add(x.href)); };

export function recent(org: string, me: string): Recent[] {
  try {
    const l: unknown = JSON.parse(localStorage.getItem(at(org, me)) || "[]");
    return Array.isArray(l) ? once(l.filter((x): x is Recent => typeof x?.href === "string" && /^\/(?!\/)/.test(x.href) && typeof x.label === "string" && typeof x.at === "string")) : [];
  } catch { return []; }
}
export function visited(org: string, me: string, v: Omit<Recent, "at">) {
  try { localStorage.setItem(at(org, me), JSON.stringify(withVisit(recent(org, me), { ...v, at: new Date().toISOString() }))); } catch { /* storage blocked */ }
}
