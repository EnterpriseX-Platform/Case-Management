"use client";
// One open data set: what it is, its files, its first rows.
import DataRowsTable from "@/components/DataRows";
import { Gone, SitePage } from "@/components/site/parts";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { LICENCES, OpenTable } from "@/lib/datasets";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { useSite } from "@/lib/site";
import { tenant } from "@/lib/tenant";
import { dt } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function OpenDataSet() {
  const { key } = useParams<{ key: string }>(), { site } = useSite(), at = `/api/public/data/${encodeURIComponent(site?.app ?? "")}/${key}`;
  const { data: d, error } = useLoad(async () => (site ? api.get<OpenTable>(at).catch((x) => { throw new Error(x.status === 404 ? "404" : x.message); }) : undefined), [at]);
  if (error === "404") return <Gone title="This data is not open any more" />;
  if (!d) return <SitePage title={t("Open data")}><Err e={error} /></SitePage>;
  const lic = LICENCES.find((l) => l.value === d.licence), file = (ext: string) => `/${tenant()}${at}.${ext}`;
  return <SitePage title={tx(d.title)} intro={tx(d.about) || undefined} back={{ href: "/data", label: t("Open data") }} actions={<><a className="btn" href={file("csv")} download>{t("Download for Excel (CSV)")}</a><a className="btn-o" href={file("json")} download>{t("Download for programs (JSON)")}</a></>}>
    <dl className="st-dl st-flat"><dt>{t("Figures as of")}</dt><dd>{dt(d.at)}</dd><dt>{t("Rows")}</dt><dd>{d.total.toLocaleString()}</dd>{lic && <><dt>{t("Licence")}</dt><dd><a href={lic.url} target="_blank" rel="noreferrer">{t(lic.label)}</a></dd></>}</dl>
    {d.rows.length ? <DataRowsTable d={d} /> : <p className="st-quiet">{t("No figures can be shown yet")}</p>}
    {d.total > d.rows.length && <p className="st-quiet">{t("The first 100 rows are shown. The files hold all of them.")}</p>}
    {d.hidden && <p className="st-quiet">{t("Groups with fewer cases than this are left out, so that nobody can be recognised")}: {d.least}</p>}</SitePage>;
}
