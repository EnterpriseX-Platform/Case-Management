"use client";
// Systems outside that apps may read and write.
import Nothing from "@/components/Nothing";
import Link from "@/components/TLink";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { SourceCall, SourceView } from "@/lib/linked";
import { dt } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { hostOf, KINDS, State } from "./parts";

export default function Sources() {
  const { data, error } = useLoad(async () => (await api.get<SourceView[] | null>("/api/sources")) ?? []);
  const { data: calls } = useLoad(async () => (await api.get<SourceCall[] | null>("/api/source-calls").catch(() => null)) ?? []);
  const add = <Link className="btn" href="/admin/sources/new">{t("Add a system")}</Link>;
  return <Page title={t("Outside systems")} actions={!!data?.length && add}>
    <Err e={error} />
    {data && !data.length && <Nothing title={t("No outside system yet")} actions={add} />}
    {!!data?.length && <div className="cx-wrap"><table className="tbl cx">
      <thead><tr><th scope="col">{t("Name")}</th><th scope="col">{t("Kind")}</th><th scope="col">{t("State")}</th><th scope="col">{t("Apps")}</th><th scope="col">{t("Last answer")}</th><th scope="col">{t("Writes without a certain end")}</th></tr></thead>
      <tbody>{data.map((s) => { const open = calls?.filter((c) => c.source === s.id).length ?? 0, apps = (s.used ?? []).map((u) => tx(u.name) || u.app).join(", "); return <tr key={s.id}>
        <td className="cx-main"><Link href={`/admin/sources/${s.id}`}>{tx(s.name) || hostOf(s)}</Link><div className="small muted">{hostOf(s)}</div></td>
        <td data-l={t("Kind")}>{KINDS[s.place.kind] ?? s.place.kind}</td><td data-l={t("State")}><div><State s={s} /></div></td><td data-l={t("Apps")} className={apps ? undefined : "e"}>{apps}</td>
        <td data-l={t("Last answer")} className={"nw" + (s.health?.ok ? "" : " e")}>{s.health?.ok ? dt(s.health.ok) : ""}</td><td data-l={t("Writes without a certain end")} className={"num" + (open ? "" : " e")}>{open || ""}</td></tr>; })}</tbody>
    </table></div>}
  </Page>;
}
