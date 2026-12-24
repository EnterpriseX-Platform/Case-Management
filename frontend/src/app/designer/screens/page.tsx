"use client";
// Screens library (Studio): layouts for task pages, case pages and role home pages.
import More from "@/components/More";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useState } from "react";
import { api, Screen } from "@/lib/api";
import { learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import NewItem from "@/components/NewItem";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";
import { roleText } from "@/lib/app";

const KIND: Record<string, string> = { task: "Work page of a step", case: "First tab of a case", portal: "Page (home page or information)", dashboard: "Dashboard" };

export default function Screens() {
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Screen[]>("/api/screens"));
  const [creating, setCreating] = useState<"task" | "portal" | "case">();
  const [e, setE] = useState<string>();
  const create = (key: string, name: string) =>
    api.put<Screen>(`/api/screens/${key}`, { key, name, kind: creating, layout: { rows: creating === "portal" ? [] : creating === "case" ? [{ cols: [{ width: 12, widget: "caseInfo" }] }] : [{ cols: [{ width: 12, widget: "form" }] }, { cols: [{ width: 12, widget: "caseInfo" }] }] } })
      .then((x) => { learn("screen", x.key, x.id ?? ""); r.push(`/designer/screens/${x.key}`); }).catch((x) => setE(x.message));
  return (
    <Page title={t("Screens")} actions={!creating && <><button className="btn" onClick={() => setCreating("portal")}>{t("New page")}</button><More><button className="btn-o" onClick={() => setCreating("task")}>{t("New work page")}</button><button className="btn-o" onClick={() => setCreating("case")}>{t("New case page")}</button></More></>}>
      <Err e={error ?? e} />
      {creating && <NewItem label={t(creating === "portal" ? "New page" : creating === "case" ? "New case page" : "New work page")} taken={(data ?? []).map((x) => x.key)} onCreate={create} onCancel={() => setCreating(undefined)} />}
      {data?.length ? (
        <div className="tbl-fit"><table className="tbl">
          <thead><tr><th>{t("Screen")}</th><th>{t("Used for")}</th><th>{t("Roles")}</th></tr></thead>
          <tbody>{data.map((s) => (
            <tr key={s.key}><td><Link href={`/designer/screens/${s.key}`}>{s.name || s.key}</Link><div className="small muted mono dev-only">{s.key}</div></td>
              <td>{t(KIND[s.kind] ?? s.kind)}</td><td>{s.roles?.length ? s.roles.map(roleText).join(", ") : t("All roles")}</td></tr>
          ))}</tbody>
        </table></div>
      ) : data && !creating && <Nothing title={t("No page yet")} actions={<button type="button" className="btn" onClick={() => setCreating("portal")}>{t("New page")}</button>}>{t("Here one makes the first page of an app, pages that tell something, and the way a step or a case looks.")}</Nothing>}
    </Page>
  );
}
