"use client";
// The names the organisation gave its roles (Access → Names of roles). Flows,
// rules and people keep the key; wherever people read or choose a role stands
// its name. Kept for the session, so that pages need not wait for it again.
import { useEffect, useState } from "react";
import { tx, type Text } from "@lowcode/core/text";
import { api, SESSION_BACK } from "./api";
import { tenant, tkey } from "./tenant";

export type RoleNames = Record<string, Text>;
let names: RoleNames | undefined, of = "";
const KEY = () => tkey("cm.roleNames");

function kept(): RoleNames | undefined {
  if (typeof window === "undefined") return;
  if (of === tenant() && names) return names;
  try { const x = sessionStorage.getItem(KEY()); if (x) { names = JSON.parse(x) as RoleNames; of = tenant() ?? ""; return names; } } catch { /* storage blocked */ }
}
export function keepRoleNames(x: RoleNames) {
  names = x; of = tenant() ?? "";
  try { sessionStorage.setItem(KEY(), JSON.stringify(x)); } catch { /* storage blocked */ }
}

/** The name of a role of the organisation, "" when it has none. */
export const orgRoleName = (key?: string) => (key ? tx(kept()?.[key]) : "");

/** Loads them once per page load; true when pages can be drawn: at once when they were known before, and also when they cannot be had. */
export function useRoleNames(me?: string): boolean {
  const [ready, setReady] = useState(() => !!kept());
  useEffect(() => {
    if (!me || !tenant()) return;
    let on = true;
    const load = () => api.get<RoleNames>("/api/role-titles").then((x) => keepRoleNames(x ?? {})).catch(() => {}).finally(() => on && setReady(true));
    load();
    window.addEventListener(SESSION_BACK, load);
    return () => { on = false; window.removeEventListener(SESSION_BACK, load); };
  }, [me]);
  return ready || (!!me && !tenant());
}

/** Roles of the organisation as choices, by their names. */
export function roleOptions(keys: Iterable<string | undefined>): { value: string; label: string }[] {
  return [...new Set([...keys].filter((k): k is string => !!k))].map((k) => ({ value: k, label: orgRoleName(k) || k })).sort((a, b) => a.label.localeCompare(b.label, "th"));
}
