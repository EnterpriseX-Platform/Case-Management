"use client";
// One open data set: what it is, its first rows, and the files to take.
import DataRowsTable from "@/components/DataRows";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { LICENCES, OpenTable } from "@/lib/datasets";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useParams } from "@/lib/nav";
import { useSiteInstead } from "@/lib/site";
import { tenant } from "@/lib/tenant";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function OpenDataSet() {
  const { app, key } = useParams<{ app: string; key: string }>(), at = `/api/public/data/${app}/${key}`;
  const { data: d, error } = useLoad(() => api.get<OpenTable>(at).catch((x) => { throw new Error(x.status === 404 ? t("This data is not open any more") : x.message); }), [at]);
  if (useSiteInstead(decodeURIComponent(app), `/data/${key}`) !== false) return null;
  const lic = LICENCES.find((l) => l.value === d?.licence), file = (ext: string) => `${tenant() ? `/${tenant()}` : ""}${at}.${ext}`;
  return <Page title={d ? tx(d.title) : t("Open data")} crumb={{ href: "/public/data", label: t("Open data") }}><Err e={error} />
    {d && <>
      {tx(d.about) && <p>{tx(d.about)}</p>}
      <dl className="ds-f"><dt>{t("From")}</dt><dd>{tx(d.appName)}</dd><dt>{t("Figures as of")}</dt><dd>{dt(d.at)}</dd><dt>{t("Licence")}</dt><dd>{lic && <a className="link" href={lic.url} target="_blank" rel="noreferrer">{t(lic.label)}</a>}</dd><dt>{t("Rows")}</dt><dd>{d.total.toLocaleString()}</dd></dl>
      <div className="bar"><a className="btn" href={file("csv")} download>{t("Download for Excel (CSV)")}</a><a className="btn-s" href={file("json")} download>{t("Download for programs (JSON)")}</a></div>
      {d.rows.length ? <DataRowsTable d={d} /> : <div className="wq-empty">{t("No figures can be shown yet")}</div>}
      {d.total > d.rows.length && <p className="small muted">{t("The first 100 rows are shown. The files hold all of them.")}</p>}
      {d.hidden && <p className="small muted">{t("Groups with fewer cases than this are left out, so that nobody can be recognised")}: {d.least}</p>}
    </>}
  </Page>;
}
