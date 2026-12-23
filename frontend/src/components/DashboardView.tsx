"use client";
// A dashboard as a block of another page: its panels with their usual days,
// without the tools. The figures follow the rights of whoever looks.
import Link from "@/components/TLink";
import { layout, ROW_H } from "@lowcode/dashboards/grid";
import type { Dash } from "@lowcode/dashboards/model";
import { dashFields, ruleWords, Subject } from "@lowcode/ui/RuleList";
import { firstChoices } from "@lowcode/dashboards/reader";
import TextPanel from "@lowcode/dashboards/TextPanel";
import WidgetView from "@lowcode/dashboards/WidgetView";
import { periodName } from "@lowcode/dashboards/words";
import Help from "@lowcode/dashboards/Help";
import { api, Case } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { Rule } from "@lowcode/dashboards/model";
import { periodDays, usePeriod } from "@/lib/period";
import { useLoad } from "@lowcode/core/useLoad";
import { resolved } from "@/lib/logql";
import { useMemo } from "react";

/** A value of the case the dashboard stands beside: its number, or one of its data. */
const caseValue = (c: Case, vars: Record<string, unknown> | undefined, from: string) => (from === "number" ? c.number : from === "fiscalYear" ? c.fiscalYear : (vars ?? c.instance.vars)[from.replace(/^data\./, "")]);

export function DashboardView({ id, match, c, vars }: { id: string; match?: { field: string; from: string }[]; c?: Case; vars?: Record<string, unknown> }) {
  const { data: d, error } = useLoad(() => api.get<Dash>(`/api/dashboards/${id}`), [id]);
  // "this budget year" is worked out as of today; the last days move by themselves
  const days = periodDays(usePeriod()), first = days?.from, last = days?.to;
  const period = useMemo(() => {
    // the year the app is looked at in; what is planned after today counts too
    if (first && last) return { days: 366, from: new Date(first + "T00:00:00").toISOString(), to: new Date(last + "T23:59:59").toISOString() };
    if (!d?.from || ((d.to ?? "now") === "now" && /^now-\d+d$/.test(d.from))) return { days: d?.days || 30 };
    const r = resolved({ from: d.from, to: d.to || "now" });
    return { days: Math.max(1, Math.ceil((+r.to - +r.from) / 864e5)), from: r.from.toISOString(), to: r.to.toISOString() };
  }, [d, first, last]);
  // only a text that says what is filtered needs the names of the fields
  const says = !!d?.widgets.some((w) => w.type === "text" && /\{\{\s*(filters|caseType)\s*\}\}/.test(w.text ?? ""));
  const { data: subjects } = useLoad(() => (says ? api.get<Subject[]>("/api/dashboards/fields").catch(() => [] as Subject[]) : Promise.resolve([] as Subject[])), [says]);
  if (!d) return error ? <div className="muted small">{t("This dashboard is not open to you.")}</div> : null;
  const only: Rule[] = (match ?? []).map((m) => ({ field: m.field, op: "eq", value: c ? String(caseValue(c, vars, m.from) ?? "") : "" }));
  if (match?.some((m) => !m.field || !m.from)) return <div><h3>{d.name}</h3><p className="muted small">{t("Choose in the page builder which data is that of the case.")}</p></div>;
  // without the value the figures would be those of every case
  if (only.some((r) => !r.value)) return <div><h3>{d.name}</h3><p className="muted small">{t(c ? "The case does not have the value these figures are about yet." : "The figures of the case are shown here.")}</p></div>;
  const filter = { ...period, process: d.process || undefined, where: [...(d.where ?? []), ...firstChoices(d)], match: only.length ? only : undefined };
  const to = period.to ? new Date(period.to) : new Date(), from = period.from ? new Date(period.from) : new Date(+to - period.days * 864e5);
  const panels = layout(d.widgets.filter((w) => w.type !== "query"));
  return <div>
    <div className="pg-dash"><h3>{d.name}</h3><Link className="link" href={`/dashboards/${id}`}>{t("Open")} →</Link></div>
    <div className="db-grid" style={{ gridAutoRows: `minmax(${ROW_H}px, auto)` }}>{panels.map((w, i) => {
      const p = w.pos!;
      return w.row ? <div key={i} className="db-row" style={{ gridColumn: "1 / -1", gridRow: `${p.y + 1} / span 1` }}><b>{w.title}</b></div>
        : <section key={i} className="db-w" style={{ gridColumn: `${p.x + 1} / span ${p.w}`, gridRow: `${p.y + 1} / span ${p.h}` }}><h4><span>{w.title}</span>{w.help && <Help title={w.title} text={w.help} />}</h4>
          <div className="db-wbody" data-room>{w.type === "text" ? <TextPanel text={w.text} widgets={d.widgets} filter={filter} tick={0} words={{ period: periodName(from, to), filters: filter.where.map((r) => ruleWords(r, dashFields(subjects ?? [], d.process, false))).join(", ") || t("All"), caseType: subjects?.find((x) => x.key === d.process)?.name ?? t("All") }} /> : <WidgetView w={w} filter={filter} tick={0} />}</div></section>;
    })}</div></div>;
}
