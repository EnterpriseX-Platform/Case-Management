"use client";
// Purposes a person can consent to: asked for once in each space.
import { useEffect, useState } from "react";
import { host } from "./host";
import { useOutside } from "./outside";
import type { Purpose } from "./types";

let cache: { space: string; data: Promise<Purpose[]> } | undefined;
export const purposesChanged = () => { cache = undefined; };
export function usePurposes(): Purpose[] | undefined {
  const out = useOutside();
  const [p, setP] = useState<Purpose[]>();
  useEffect(() => {
    if (out) return;
    const space = host().space?.() ?? "";
    if (!cache || cache.space !== space) cache = { space, data: Promise.resolve(host().purposes?.() ?? []) };
    cache.data.then(setP).catch(() => { cache = undefined; });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  return out?.purposes ?? p;
}
