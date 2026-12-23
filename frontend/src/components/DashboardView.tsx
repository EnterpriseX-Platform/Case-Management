"use client";
// A dashboard as a block of another page: its panels with their usual days,
// without the tools. The figures follow the rights of whoever looks.
import Link from "@/components/TLink";
import { layout, ROW_H } from "@/app/dashboards/grid";
import type { Dash } from "@/app/dashboards/model";
import WidgetView from "@/app/dashboards/WidgetView";
import { api, Case } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { Rule } from "@/app/dashboards/model";
import { useLoad } from "@/lib/useLoad";
import { resolved } from "@/lib/logql";
import { useMemo } from "react";

/** A value of the case the dashboard stands beside: its number, or one of its data. */
const caseValue = (c: Case, vars: Record<string, unknown> | undefined, from: string) => (from === "number" ? c.number : from === "fiscalYear" ? c.fiscalYear : (vars ?? c.instance.vars)[from.replace(/^data\./, "")]);

export function DashboardView({ id, match, c, vars }: { id: string; match?: { field: string; from: string }[]; c?: Case; vars?: Record<string, unknown> }) {
  const { data: d, error } = useLoad(() => api.get<Dash>(`/api/dashboards/${id}`), [id]);
  // "this budget year" is worked out as of today; the last days move by themselves
  const period = useMemo(() => {
    if (!d?.from || ((d.to ?? "now") === "now" && /^now-\d+d$/.test(d.from))) return { days: d?.days || 30 };
    const { from, to } = resolved({ from: d.from, to: d.to || "now" });
    return { days: Math.max(1, Math.ceil((+to - +from) / 864e5)), from: from.toISOString(), to: to.toISOString() };
  }, [d]);
  if (!d) return error ? <div className="muted small">{t("This dashboard is not open to you.")}</div> : null;
  const only: Rule[] = (match ?? []).map((m) => ({ field: m.field, op: "eq", value: c ? String(caseValue(c, vars, m.from) ?? "") : "" }));
  if (match?.some((m) => !m.field || !m.from)) return <div><h3>{d.name}</h3><p className="muted small">{t("Choose in the page builder which data is that of the case.")}</p></div>;
  // without the value the figures would be those of every case
  if (only.some((r) => !r.value)) return <div><h3>{d.name}</h3><p className="muted small">{t(c ? "The case does not have the value these figures are about yet." : "The figures of the case are shown here.")}</p></div>;
  const panels = layout(d.widgets.filter((w) => w.type !== "query"));
  return <div>
    <div className="pg-dash"><h3>{d.name}</h3><Link className="link" href={`/dashboards/${id}`}>{t("Open")} →</Link></div>
    <div className="db-grid" style={{ gridAutoRows: ROW_H }}>{panels.map((w, i) => {
      const p = w.pos!;
      return w.row ? <div key={i} className="db-row" style={{ gridColumn: "1 / -1", gridRow: `${p.y + 1} / span 1` }}><b>{w.title}</b></div>
        : <section key={i} className="db-w" style={{ gridColumn: `${p.x + 1} / span ${p.w}`, gridRow: `${p.y + 1} / span ${p.h}` }}><h4><span>{w.title}</span></h4>
          <div className="db-wbody" data-room><WidgetView w={w} filter={{ ...period, process: d.process || undefined, where: d.where, match: only.length ? only : undefined }} tick={0} /></div></section>;
    })}</div></div>;
}
