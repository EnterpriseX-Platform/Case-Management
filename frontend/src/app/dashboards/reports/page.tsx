"use client";
// Report templates: tabular reports over cases, run on screen, exported and scheduled.
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { api, ProcessDef } from "@/lib/api";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { useMyAccess } from "@/lib/access";
import { timeOf, UNITS } from "../model";
import { Err, Page } from "@/components/ui";
import { GROUPS, newTemplate, ReportTemplate } from "./model";

/** What a report is grouped by; a field of the data by the length of time or just as one. */
function groupWords(by = "") {
  const time = timeOf(by), g = GROUPS.find((x) => x.value === (time?.date ?? by));
  const word = g ? t(g.label) : t("Case data");
  return time ? `${word} · ${t(UNITS.find((u) => u.value === time.unit)!.label)}` : word;
}

export default function ReportsPage() {
  const acc = useMyAccess();
  const r = useRouter();
  const canBuild = acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage";
  const { data, error } = useLoad(() => api.get<ReportTemplate[]>("/api/report-templates"));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const create = () => api.put<ReportTemplate>("/api/report-templates/new", newTemplate()).then((x) => r.push(`/dashboards/reports/${x.id}?edit=1`));
  return (
    <Page title={t("Reports")} actions={canBuild ? <button className="btn" onClick={create}>+ {t("Report")}</button> : null}>
      <Err e={error} />
      {data?.length ? (
        <table className="tbl">
          <thead><tr><th>{t("Name")}</th><th>{t("Case type")}</th><th>{t("Grouped by")}</th><th>{t("Schedule")}</th><th>{t("Updated")}</th></tr></thead>
          <tbody>{data.map((x) => (
            <tr key={x.id}>
              <td><Link href={`/dashboards/reports/${x.id}`}>{x.name}</Link>{x.description && <div className="small muted">{x.description}</div>}</td>
              <td>{procs?.find((p) => p.key === x.process)?.name ?? (x.process || t("All case types"))}</td>
              <td>{groupWords(x.groupBy)}</td>
              <td className="small">{x.schedule?.enabled ? `${t(x.schedule.every)} ${x.schedule.at ?? ""}` : "—"}</td>
              <td className="small nw">{dt(x.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table>
      ) : data && <div className="wq-empty">{t("No reports yet.")}{canBuild && <div className="mt"><button className="btn" onClick={create}>+ {t("Report")}</button></div>}</div>}
    </Page>
  );
}
