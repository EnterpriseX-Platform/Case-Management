"use client";
// Screens library (Studio): layouts for task pages, case pages and role home pages.
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useState } from "react";
import { api, Screen } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import NewItem from "@/components/NewItem";
import { Empty, Err, Page } from "@/components/ui";

const KIND: Record<string, string> = { task: "Work page of a step", case: "First tab of a case", portal: "Page (home page or information)", dashboard: "Dashboard" };

export default function Screens() {
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Screen[]>("/api/screens"));
  const [creating, setCreating] = useState<"task" | "portal" | "case">();
  const [e, setE] = useState<string>();
  const create = (key: string, name: string) =>
    api.put(`/api/screens/${key}`, { key, name, kind: creating, layout: { rows: creating === "portal" ? [] : creating === "case" ? [{ cols: [{ width: 12, widget: "caseInfo" }] }] : [{ cols: [{ width: 12, widget: "form" }] }, { cols: [{ width: 12, widget: "caseInfo" }] }] } })
      .then(() => r.push(`/designer/screens/${key}`)).catch((x) => setE(x.message));
  return (
    <Page title={t("Screens")} actions={!creating && <><button className="btn-o" onClick={() => setCreating("task")}>{t("New work page")}</button><button className="btn-o" onClick={() => setCreating("case")}>{t("New case page")}</button><button className="btn" onClick={() => setCreating("portal")}>{t("New page")}</button></>}>
      <Err e={error ?? e} />
      {creating && <NewItem label={t(creating === "portal" ? "New page" : creating === "case" ? "New case page" : "New work page")} onCreate={create} onCancel={() => setCreating(undefined)} />}
      {data?.length ? (
        <table className="tbl">
          <thead><tr><th>{t("Screen")}</th><th>{t("Used for")}</th><th>{t("Roles")}</th></tr></thead>
          <tbody>{data.map((s) => (
            <tr key={s.key}><td><Link href={`/designer/screens/${s.key}`}>{s.name || s.key}</Link><div className="small muted mono dev-only">{s.key}</div></td>
              <td>{t(KIND[s.kind] ?? s.kind)}</td><td>{s.roles?.length ? s.roles.join(", ") : t("All roles")}</td></tr>
          ))}</tbody>
        </table>
      ) : data && <Empty>-</Empty>}
    </Page>
  );
}
