"use client";
// Operations overview: what needs attention now, flow of cases over the
// period, SLA health, where cases are, and who carries the work.
import Link from "@/components/TLink";
import { useState } from "react";
import { api, ProcessDef } from "@/lib/api";
import { locale, t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { GroupedBars, StackBar } from "@lowcode/dashboards/Charts";
import Figures from "@/components/Figures";
import { nameWords } from "@/lib/words";
import { Err, Page } from "@/components/ui";

type Overview = {
  days: { day: string; started: number; completed: number }[]; running: number; completed: number; started: number;
  cycleP50Hours: number; cycleP90Hours: number; sla: Record<string, number>;
  byStage: { key: string; name: string; count: number }[] | null;
  workload: { user: string; /** missing from an older server */ uid?: string; name: string; open: number; overdue: number; away: boolean; done: number }[] | null;
  unassigned: number; incidents: number;
};

const hours = (h: number) => (h === 0 ? "-" : h < 1 ? `${Math.max(1, Math.round(h * 60))} ${t("minutes")}` : h < 24 ? `${h.toFixed(1)} ${t("h")}` : `${(h / 24).toFixed(1)} ${t("d")}`);
const dayLabel = (d: string) => new Date(d).toLocaleDateString(locale(), { day: "numeric", month: "short" });

export default function Overview() {
  const [proc, setProc] = useState("");
  const [days, setDays] = useState(30);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: o, error } = useLoad(() => api.get<Overview>(`/api/monitor/overview?process=${proc}&days=${days}`), [proc, days]);
  return (
    <Page title={t("Overview")}>
      <div className="filters">
        <Dropdown placeholder={t("All case types")} value={proc} onChange={setProc} options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        <div className="seg">{[7, 30, 90].map((d) => <button key={d} className={days === d ? "on" : ""} onClick={() => setDays(d)}>{d} {t("days")}</button>)}</div>
      </div>
      <Err e={error} />
      {o && <Figures label={t("What needs attention now")} list={[
        { label: t("Work past its due date"), value: o.sla.overdue, href: "/ops/cases?sla=overdue", tone: o.sla.overdue ? "bad" : undefined },
        { label: t("Cases the system could not go on with"), value: o.incidents, href: "/incidents", tone: o.incidents ? "bad" : undefined },
        { label: t("Waiting for someone to pick up"), value: o.unassigned, href: "/ops/queues", tone: o.unassigned ? "warn" : undefined },
        { label: t("Open now"), value: o.running, href: "/ops/cases" },
      ]} />}
      {o && (
        <>
          <div className="cols">
            <section className="card">
              <h3>{t("Cases started and closed")}</h3>
              <GroupedBars data={(o.days ?? []).map((d) => ({ x: d.day, values: { started: d.started, completed: d.completed } }))}
                series={[{ key: "started", label: t("Started"), color: "var(--series-1)" }, { key: "completed", label: t("Closed"), color: "var(--series-2)" }]}
                xLabel={dayLabel} />
            </section>
            <section className="card">
              <h3>{t("In the period")}</h3>
              <dl className="sm-l">
                <div><dt>{t("Started")}</dt><dd>{o.started}</dd></div><div><dt>{t("Closed")}</dt><dd>{o.completed}</dd></div>
                <div><dt>{t("Half of the cases closed within")}</dt><dd>{hours(o.cycleP50Hours)}</dd></div><div><dt>{t("9 in 10 cases closed within")}</dt><dd>{hours(o.cycleP90Hours)}</dd></div>
              </dl>
            </section>
          </div>
          <div className="cols mt">
            <section className="card">
              <h3>{t("Open work against SLA")}</h3>
              <StackBar parts={[
                { key: "ontime", label: t("On time"), value: o.sla.ontime, color: "var(--status-good)" },
                { key: "atrisk", label: t("Past goal"), value: o.sla.atrisk, color: "var(--status-warn)" },
                { key: "overdue", label: t("Overdue"), value: o.sla.overdue, color: "var(--status-bad)" },
                { key: "none", label: t("No SLA"), value: o.sla.none, color: "var(--status-none)" },
              ]} />
              <h3 className="mt">{t("Open cases by stage")}</h3>
              {!(o.byStage ?? []).length ? <div className="small muted">{t("No open cases")}</div> : <ul className="sm-b">{(o.byStage ?? []).map((s) => (
                <li key={s.key}><Link href={`/ops/cases?stage=${encodeURIComponent(s.key)}`}><span>{nameWords(s.name) || t("Without a stage")}</span><b>{s.count}</b><i aria-hidden style={{ width: `${(s.count / Math.max(...o.byStage!.map((x) => x.count))) * 100}%` }} /></Link></li>))}</ul>}
            </section>
            <section className="card">
              <h3>{t("Who carries the work")}</h3>
              <table className="tbl">
                <thead><tr><th>{t("Person")}</th><th className="r">{t("Open")}</th><th className="r">{t("Overdue")}</th><th className="r">{t("Done")}</th></tr></thead>
                <tbody>{(o.workload ?? []).map((p) => (
                  <tr key={p.user}>
                    <td><Link href={`/ops/cases?assignee=${encodeURIComponent(p.uid ?? p.user)}`}>{p.name}</Link>{p.away && <span className="small muted"> ({t("away")})</span>}</td>
                    <td className="r">{p.open}</td><td className={"r" + (p.overdue ? " late-t" : "")}>{p.overdue}</td><td className="r">{p.done}</td>
                  </tr>
                ))}</tbody>
              </table>
            </section>
          </div>
        </>
      )}
    </Page>
  );
}
