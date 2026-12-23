"use client";
// A page is made in the look of the app that shows it, with the services of
// that app beside it: one should not write for a green page and see a blue one.
import { useMemo } from "react";
import { api, type ProcessDef } from "@/lib/api";
import type { AppContent } from "@/lib/app";
import { wearer } from "@/lib/wearer";
import { useLoad } from "@lowcode/core/useLoad";
import { effective, themeVars, useTheme } from "@lowcode/look/theme";

type Use = { kind: string; key: string };
/** The app a page belongs to: the one that shows it, when it is only one. */
export function useWearer(page: string, processes?: ProcessDef[]) {
  const org = useTheme();
  const { data } = useLoad(async () => {
    const apps = [...new Set(((await api.get<Use[]>(`/api/uses/screen/${encodeURIComponent(page)}`)) ?? []).filter((u) => u.kind === "app").map((u) => u.key))];
    if (apps.length !== 1) return null;
    const a = await api.get<{ key: string; draft?: AppContent }>(`/api/apps/${encodeURIComponent(apps[0])}`);
    return a.draft ? { key: a.key, c: a.draft } : null;
  }, [page]);
  return useMemo(() => {
    if (!data) return undefined;
    const w = wearer(data.key, data.c, page, new Map((processes ?? []).map((p) => [p.key, p.name]))), t = effective(org, ...w.own);
    return { ...w, vars: { ...themeVars(t), fontFamily: "var(--font)", color: "var(--cds-text-primary)" } as React.CSSProperties };
  }, [data, processes, org, page]);
}
