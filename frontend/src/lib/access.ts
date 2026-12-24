"use client";
// The signed-in person's access (case types and areas), loaded once per page.
import { useEffect, useState } from "react";
import { appHere, tp } from "./tenant";
import { api, getSession, MyAccess, Right, SESSION_BACK } from "./api";

let cache: MyAccess | null = null;
let cacheOf = ""; // the app the rights were read in
let inflight: Promise<MyAccess> | null = null;

export function useMyAccess(): MyAccess | null {
  if (typeof window !== "undefined" && cacheOf !== appHere()) { cacheOf = appHere(); cache = null; inflight = null; }
  const here = typeof window === "undefined" ? "" : appHere();
  const [a, setA] = useState<MyAccess | null>(cache);
  useEffect(() => {
    const load = () => {
      if (cache) return setA(cache);
      if (!getSession()) return; // a page for everyone, or the sign-in
      inflight = inflight ?? api.get<MyAccess>("/api/me/access");
      inflight.then((x) => { if (cacheOf === here) { cache = x; setA(x); } }).catch(() => {}).finally(() => { inflight = null; });
    };
    load();
    window.addEventListener(SESSION_BACK, load);
    window.addEventListener("cm-session", load);
    return () => { window.removeEventListener(SESSION_BACK, load); window.removeEventListener("cm-session", load); };
  }, [here]);
  return a;
}

export const viewingAs = () => { try { return sessionStorage.getItem("cm.viewAs") || ""; } catch { return ""; } };
export function setViewAs(roles: string) {
  try { if (roles) sessionStorage.setItem("cm.viewAs", roles); else sessionStorage.removeItem("cm.viewAs"); } catch { /* storage blocked */ }
  location.assign(tp(roles ? "/home" : "/admin/access"));
}

/** Whether the person may open new cases of a case type here; outside every app, those of an app are opened there. */
export function canCreate(acc: MyAccess | null, key: string) {
  const a = acc?.caseTypes[key];
  return !a || (!a.apps?.length && (a.level === "work" || a.level === "manage") && (!a.actions || !!a.actions.create));
}

/** Whether the person may take cases of a case type out that way; without one, of any case type. The server decides again. */
export function mayTake(acc: MyAccess | null, right: Right, key?: string) {
  if (!acc) return true;
  const one = key ? acc.caseTypes[key] : undefined;
  if (key) return !one?.without?.includes(right);
  const seen = Object.values(acc.caseTypes).filter((a) => a.level !== "none");
  return !seen.length || seen.some((a) => !a.without?.includes(right));
}
