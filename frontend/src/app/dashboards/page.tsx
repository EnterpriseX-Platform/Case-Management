"use client";
// Dashboards the person can see (their own and those shared with their roles).
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { api } from "@/lib/api";
import { dt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { Err, Page } from "@/components/ui";
import { Dash, starterDashboard } from "./model";

export default function DashboardsPage() {
  const s = useSession();
  const acc = useMyAccess();
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Dash[]>("/api/dashboards"));
  const canBuild = acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage";
  const create = () => api.put<Dash>("/api/dashboards/new", starterDashboard()).then((d) => r.push(`/dashboards/${d.id}?edit=1`));
  return (
    <Page title={t("Dashboards")} actions={canBuild ? <button className="btn" onClick={create}>+ {t("Dashboard")}</button> : null}>
      <Err e={error} />
      {data?.length ? (
        <table className="tbl">
          <thead><tr><th>{t("Name")}</th><th>{t("Shared with")}</th><th>{t("Widgets")}</th><th>{t("Updated")}</th></tr></thead>
          <tbody>{data.map((d) => (
            <tr key={d.id}>
              <td><Link href={`/dashboards/${d.id}`}>{d.name}</Link>{d.owner === s?.id && <span className="small muted"> · {t("yours")}</span>}</td>
              <td className="small">{d.roles?.length ? d.roles.map((x) => (x === "*" ? t("everyone") : x)).join(", ") : t("only the owner")}</td>
              <td className="r">{(d.widgets ?? []).length}</td>
              <td className="small nw">{dt(d.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table>
      ) : data && <div className="wq-empty">{t("No dashboards shared with you yet.")}{canBuild && <div className="mt"><button className="btn" onClick={create}>+ {t("Dashboard")}</button></div>}</div>}
    </Page>
  );
}
