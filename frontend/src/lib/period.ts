"use client";
// The year an app is looked at in. It stands in the header, is remembered per
// person by the server, and lists, dashboards and counters follow it.
import { useEffect, useState } from "react";
import { api } from "./api";
import { useApp } from "./app";
import { yearDays } from "@lowcode/tables/caselist";

export type Period = { /** fiscalYear | calendarYear */ by: string; years: number[]; /** 0: every year */ year: number };

let chosen: { app: string; year: number } | undefined;
const subs = new Set<() => void>();

/** The period of the current app with the year chosen now; undefined where an app has none. */
export function usePeriod(): Period | undefined {
  const { app } = useApp();
  const [, set] = useState(0);
  useEffect(() => {
    const f = () => set((n) => n + 1);
    subs.add(f);
    return () => { subs.delete(f); };
  }, []);
  if (!app?.period) return undefined;
  return chosen?.app === app.key ? { ...app.period, year: chosen.year } : app.period;
}

export function chooseYear(app: string, year: number) {
  chosen = { app, year };
  subs.forEach((f) => f());
  // it holds for this visit even when it cannot be remembered
  api.put("/api/app/year", { year }).catch(() => {});
}

/** The days of the chosen year, for a dashboard; undefined for every year. */
export const periodDays = (p?: Period) => (p && p.year ? yearDays(p.by, p.year) : undefined);
