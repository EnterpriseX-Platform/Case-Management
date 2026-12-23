"use client";
// Written text of a dashboard with values of the page in it: the period, the
// filters, today, and figures of its key figure panels.
import { useEffect, useState } from "react";
import { locale, t } from "@lowcode/core/i18n";
import { asked } from "./query";
import { slotsOf } from "@lowcode/core/template";
import RichText from "@lowcode/ui/RichText";
import type { DashFilter } from "./Drill";
import type { Result, Widget } from "./model";
import { say } from "./figures";
import { formatOf } from "./ChartBody";

/** The places a text may have, for the menu of the editor. */
export const textSlots = (widgets: Widget[]) => [
  { value: "period", label: t("Period of the page") }, { value: "filters", label: t("What is filtered") }, { value: "caseType", label: t("Case type of the page") }, { value: "today", label: t("Today") },
  ...widgets.filter((w) => w.type === "figures" && w.id).flatMap((w) => (w.measures ?? []).flatMap((m, i) => (m.hide ? [] : [{ value: `fig.${w.id}.${m.id ?? i}`, label: `${w.title}: ${m.label}` }]))),
];

export type PageWords = { period: string; filters: string; caseType: string };
export default function TextPanel({ text, widgets, filter, tick, words }: { text?: string; widgets: Widget[]; filter: DashFilter; tick: number; words: PageWords }) {
  const slots = slotsOf(text ?? ""), wanted = [...new Set(slots.flatMap((x) => /^fig\.([^.]+)\./.exec(x)?.[1] ?? []))], from = widgets.filter((w) => w.id && w.type === "figures" && wanted.includes(w.id));
  const [got, setGot] = useState<Record<string, Result>>({});
  const key = JSON.stringify([from, filter, tick]);
  useEffect(() => {
    let dead = false;
    from.forEach((w) => asked(w, filter).then((r) => { if (!dead) setGot((x) => ({ ...x, [w.id!]: r })); }).catch(() => {}));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  const values: Record<string, string> = { ...words, today: new Date().toLocaleDateString(locale(), { dateStyle: "long" }) };
  slots.forEach((x) => {
    const [, id, no] = /^fig\.([^.]+)\.(.+)$/.exec(x) ?? [], w = from.find((y) => y.id === id);
    if (!id) return;
    const ms = w?.measures ?? [], own = ms.findIndex((m) => m.id === no), i = own >= 0 ? own : Number(no), r = w && got[id], at = r?.cols?.findIndex((c) => c.measure === i) ?? -1, v = at >= 0 ? r!.rows[at]?.[1] : null;
    values[x] = v == null ? (w && !r ? "…" : "—") : say(Number(v), formatOf(w!, r!.cols![at]), r!.cols![at].format === "percent");
  });
  return <RichText text={text} fill={{ values }} />;
}
