"use client";
// The signed-in person's access (case types and areas), loaded once per page.
import { useEffect, useState } from "react";
import { tp } from "./tenant";
import { api, MyAccess } from "./api";

let cache: MyAccess | null = null;
let inflight: Promise<MyAccess> | null = null;

export function useMyAccess(): MyAccess | null {
  const [a, setA] = useState<MyAccess | null>(cache);
  useEffect(() => {
    if (cache) return;
    inflight = inflight ?? api.get<MyAccess>("/api/me/access");
    inflight.then((x) => { cache = x; setA(x); }).catch(() => {}).finally(() => { inflight = null; });
  }, []);
  return a;
}

export const viewingAs = () => { try { return sessionStorage.getItem("cm.viewAs") || ""; } catch { return ""; } };
export function setViewAs(roles: string) {
  try { if (roles) sessionStorage.setItem("cm.viewAs", roles); else sessionStorage.removeItem("cm.viewAs"); } catch { /* storage blocked */ }
  location.assign(tp(roles ? "/home" : "/admin/access"));
}

/** Whether the person may open new cases of a case type. */
export function canCreate(acc: MyAccess | null, key: string) {
  const a = acc?.caseTypes[key];
  return !a || ((a.level === "work" || a.level === "manage") && (!a.actions || !!a.actions.create));
}
