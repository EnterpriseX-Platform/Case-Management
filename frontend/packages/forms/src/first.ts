"use client";
// First values taken from the person and their organisation.
import { useEffect, useState } from "react";
import type { Field } from "@lowcode/core/types";
import { host } from "@lowcode/core/host";
import { useOutside } from "@lowcode/core/outside";

let known: Record<string, string> = {};
const NONE = {};

/** What the fields start with; undefined until it is known. */
export function useFirst(fields: Field[]): Record<string, string> | undefined {
  const outside = !!useOutside();
  const need = outside ? "" : [...new Set(fields.map((f) => f.first ?? "").filter((s) => s && !s.startsWith("case.")))].sort().join("\n");
  const [got, set] = useState<{ need: string; v: Record<string, string> }>();
  useEffect(() => {
    if (!need) return;
    let old = false;
    Promise.resolve(host().first?.values(need.split("\n")) ?? {} as Record<string, string>)
      .then((v) => { known = { ...known, ...v }; if (!old) set({ need, v }); }).catch(() => { if (!old) set({ need, v: known }); });
    return () => { old = true; };
  }, [need]);
  return !need ? NONE : got?.need === need ? got.v : undefined;
}
