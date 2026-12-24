"use client";
// The tables of a database as choices, searched over there. "public.*" stands
// for a whole schema. Paths of an API cannot be asked for: they are written.
import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { answered, type ObjectInfo, type Source } from "@/lib/linked";
import type { Option } from "@lowcode/ui/Dropdown";
import { hostOf } from "../parts";

/** With what is chosen already, which may stand further down over there. */
export const withChosen = (options: Option[], chosen: string[]): Option[] => [...chosen.filter((x) => x && !options.some((o) => o.value === x)).map((x) => ({ value: x, label: x })), ...options];

export function useObjects(s: Pick<Source, "id" | "place">) {
  const [q, setQ] = useState(""), [open, setOpen] = useState(false), [found, setFound] = useState<ObjectInfo[]>([]), [note, setNote] = useState<string>(), pg = s.place.kind === "postgres", host = hostOf(s);
  useEffect(() => {
    if (!pg || !open || !s.id) return;
    let on = true;
    const id = setTimeout(() => { api.post<ObjectInfo[] | null>(`/api/sources/${s.id}/objects`, { q }).then(answered(host)).then((x) => { if (on) { setFound(x ?? []); setNote(undefined); } }).catch((x) => { if (on) setNote(x.message); }); }, q ? 250 : 0);
    return () => { on = false; clearTimeout(id); };
  }, [pg, open, q, s.id, host]);
  const schemas = [...new Set(found.map((x) => `${x.object.split(".")[0]}.*`))];
  const options: Option[] = [...schemas.map((x) => ({ value: x, label: x, hint: t("every table of it") })), ...found.map((x) => ({ value: x.object, label: x.object, hint: x.about || (x.kind === "view" ? t("view") : undefined) }))];
  const search = useCallback((x: string) => setQ(x), []);
  return { options, server: pg ? { search, open: setOpen, note } : undefined };
}
