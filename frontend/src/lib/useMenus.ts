"use client";
// The apps of the signed-in person: those of the platform (menus.ts) and
// those made in the studio. Used by the frame of an organisation and by the
// pages of the platform, which stand outside every organisation.
import { useEffect, useState } from "react";
import { viewingAs, useMyAccess } from "./access";
import { api, type Session } from "./api";
import type { MyApp } from "./app";
import { learn } from "./href";
import { entriesOf, opensApp, SYSTEM_APPS, type SystemApp, type Wearer } from "./menus";
import { useNews } from "./news";
import { tenant, tkey } from "./tenant";
import { has } from "./useSession";

function useMyApps(me?: string): MyApp[] {
  const [a, setA] = useState<MyApp[]>([]);
  useEffect(() => { if (me && tenant()) api.get<MyApp[]>("/api/my/apps").then((x) => { for (const a of x ?? []) learn("app", a.key, a.id ?? ""); setA(x ?? []); }).catch(() => {}); }, [me]);
  return a;
}

/** Whether the person looks after the whole platform: asked once per page load, and only for administrators. */
let asked: { of: string; is: Promise<boolean> } | null = null;
function usePlatform(s: Session | null | undefined) {
  const [is, setIs] = useState(false), of = has(s, "cm:admin") && tenant() ? `${tenant()}:${s!.id}` : "";
  useEffect(() => {
    if (!of) return setIs(false);
    let on = true;
    if (asked?.of !== of) asked = { of, is: api.get<{ platformAdmin: boolean }>("/api/platform/me").then((x) => !!x.platformAdmin).catch(() => { asked = null; return false; }) };
    asked.is.then((x) => { if (on) setIs(x); });
    return () => { on = false; };
  }, [of]);
  return is;
}

export function useMenus(s: Session | null | undefined) {
  const acc = useMyAccess(), apps = useMyApps(s?.id), news = useNews(s?.id), platform = usePlatform(s);
  const w: Wearer = { has: (r) => has(s, r), acc, duties: apps.flatMap((a) => a.duties ?? []), news: !!(news?.items.length || news?.mayWrite || news?.mayApprove), platform, viewing: typeof window !== "undefined" && !!viewingAs() };
  return { apps, news, read: !!acc, mine: s ? SYSTEM_APPS.filter((a) => opensApp(a, w)) : [], entries: (a: SystemApp) => entriesOf(a, w) };
}

const CAME = "cm.inApp"; // the app one works in, in this window
const INTO = "in"; // the app chosen in the switcher, in the address until the page has come up
/** The app one is in: the one just chosen, that of this step of the history (Back), or the last one of this window. */
export const cameFrom = () => {
  const chosen = new URLSearchParams(location.search).get(INTO) ?? (history.state?.cmIn as string | undefined);
  if (chosen) return chosen;
  try { return sessionStorage.getItem(tkey(CAME)); } catch { return null; }
};
export const goInto = (key: string) => { try { sessionStorage.setItem(tkey(CAME), key); } catch { /* storage blocked */ } };
/** The address that opens a page in this app. */
export const into = (href: string, key: string) => `${href}${href.includes("?") ? "&" : "?"}${INTO}=${encodeURIComponent(key)}`;
/** Remembers the app for this window and for this step of the history, and takes it out of the address. */
export function stayIn(key: string) {
  goInto(key);
  const u = new URL(location.href), had = u.searchParams.has(INTO);
  if (!had && history.state?.cmIn === key) return;
  u.searchParams.delete(INTO);
  // without the marks of the router it takes the new address over; with them it leaves the entry alone
  history.replaceState(had ? { cmIn: key } : { ...history.state, cmIn: key }, "", u.pathname + u.search + u.hash);
}
