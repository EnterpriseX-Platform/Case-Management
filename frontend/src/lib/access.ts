"use client";
// The signed-in person's access (case types and areas), loaded once per page.
import { useEffect, useState } from "react";
import { appKey, tp } from "./tenant";
import { api, getSession, MyAccess, SESSION_BACK } from "./api";

let cache: MyAccess | null = null;
let cacheOf = ""; // the app the rights were read in
let inflight: Promise<MyAccess> | null = null;

export function useMyAccess(): MyAccess | null {
  if (typeof window !== "undefined" && cacheOf !== appKey()) { cacheOf = appKey(); cache = null; inflight = null; }
  const here = typeof window === "undefined" ? "" : appKey();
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
