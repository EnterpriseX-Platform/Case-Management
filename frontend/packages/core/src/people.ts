"use client";
// Names of the people of the organisation by account, loaded once and only
// where a field holds a person.
import { useEffect, useState } from "react";
import { host, type Person } from "./host.ts";

export const peopleNames: Record<string, string> = {};
const gone = new Set<string>();
const same: Record<string, string> = {}; // what tells people of one name apart

/** A person where one is chosen: the name, with a word beside it when somebody else has the same. */
export const personLabel = (u: Person) => (u.name || u.id) + (u.same ? ` (${u.same})` : "");

let loading: Promise<void> | undefined;

function load() {
  loading ??= Promise.resolve(host().people?.() ?? [])
    .then((us) => { for (const u of us ?? []) { peopleNames[u.id] = u.name || u.id; if (u.active === false) gone.add(u.id); if (u.same) same[u.id] = u.same; } })
    .catch(() => { loading = undefined; });
  return loading;
}

/** Everybody who can be chosen, and those already chosen. */
export const peopleOptions = (keep: unknown[] = []) => Object.entries(peopleNames).filter(([id]) => !gone.has(id) || keep.includes(id))
  .map(([id, name]) => ({ value: id, label: personLabel({ id, name, same: same[id] }) })).sort((a, b) => a.label.localeCompare(b.label, "th"));

/** Loads the names when they are needed; true once they are there. */
export function usePeople(on = true) {
  const [ready, set] = useState(false);
  useEffect(() => { if (on) load()?.then(() => set(true)); }, [on]);
  return ready;
}
