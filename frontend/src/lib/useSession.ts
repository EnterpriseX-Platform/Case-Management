"use client";
import { useEffect, useState } from "react";
import { api, getSession, Session, SESSION_BACK } from "./api";

// System rights (admin, supervisor, designer, approver) come from the
// server, which maps the organisation's own sign-in role names to them.
let rights: { id: string; roles: string[] } | null = null;
let loading: Promise<void> | null = null;
const subs = new Set<() => void>(); // every part of the page hears when the rights arrive

export function useSession() {
  const [s, setS] = useState<Session | null | undefined>(undefined);
  useEffect(() => {
    const merge = (x: Session | null) => (x && rights && rights.id === x.id ? { ...x, roles: Array.from(new Set([...x.roles, ...rights.roles])) } : x);
    const f = () => {
      const cur = getSession();
      setS(merge(cur));
      if (cur && (!rights || rights.id !== cur.id) && !loading) {
        loading = api.get<{ id: string; roles: string[] }>("/api/me").then((me) => { rights = { id: cur.id, roles: me.roles ?? [] }; subs.forEach((g) => g()); })
          .catch(() => {}).finally(() => { loading = null; });
      }
    };
    subs.add(f);
    f();
    window.addEventListener("cm-session", f);
    window.addEventListener("storage", f);
    window.addEventListener(SESSION_BACK, f);
    return () => { subs.delete(f); window.removeEventListener("cm-session", f); window.removeEventListener("storage", f); window.removeEventListener(SESSION_BACK, f); };
  }, []);
  return s;
}

export const has = (s: Session | null | undefined, role: string) =>
  !!s && (s.roles.includes(role) || s.roles.includes("cm:admin"));
