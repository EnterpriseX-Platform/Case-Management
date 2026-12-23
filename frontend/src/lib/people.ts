"use client";
// Names of the people of the organisation by account, loaded once and only
// where a field holds a person.
import { useEffect, useState } from "react";
import { api } from "./api";

export const peopleNames: Record<string, string> = {};
const gone = new Set<string>();
let loading: Promise<void> | undefined;

function load() {
  loading ??= api.get<{ id: string; name?: string; active?: boolean }[]>("/api/users")
    .then((us) => { for (const u of us ?? []) { peopleNames[u.id] = u.name || u.id; if (u.active === false) gone.add(u.id); } })
    .catch(() => { loading = undefined; });
  return loading;
}

/** Everybody who can be chosen, and those already chosen. */
export const peopleOptions = (keep: unknown[] = []) => Object.entries(peopleNames).filter(([id]) => !gone.has(id) || keep.includes(id))
  .map(([value, label]) => ({ value, label })).sort((a, b) => a.label.localeCompare(b.label, "th"));

/** Loads the names when they are needed; true once they are there. */
export function usePeople(on = true) {
  const [ready, set] = useState(false);
  useEffect(() => { if (on) load()?.then(() => set(true)); }, [on]);
  return ready;
}
