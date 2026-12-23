"use client";
// Organisation names by code, loaded once, so org fields show names.
import { useEffect, useState } from "react";
import { api, Organization } from "./api";

export const orgNames: Record<string, string> = {};
let loading: Promise<void> | undefined;

export function loadOrgs() {
  loading ??= api.get<Organization[]>("/api/organizations")
    .then((os) => { for (const o of os ?? []) orgNames[o.code] = o.name; })
    .catch(() => { loading = undefined; });
  return loading;
}

/** Every organisation, to choose from. */
export const orgOptions = async () => { await loadOrgs(); return Object.entries(orgNames).map(([value, label]) => ({ value, label })); };

/** Re-renders the caller once organisation names are known. */
export function useOrgNames() {
  const [, set] = useState(0);
  useEffect(() => { loadOrgs()?.then(() => set((n) => n + 1)); }, []);
}
