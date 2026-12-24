"use client";
// The catalogue of open data, for everybody.
import Link from "@/components/TLink";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { LICENCES, OpenTable } from "@/lib/datasets";
import { learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function OpenDataPage() {
  const { data, error } = useLoad(() => api.get<OpenTable[]>("/api/public/data").then((x) => { for (const o of x ?? []) learn("app", o.app, o.appId ?? ""); return x; }));
  return <Page title={t("Open data")} crumb={{ href: "/public", label: t("Online services") }}><Err e={error} />
    {data && (data.length ? <ul className="pu-l">{data.map((x) => <li key={`${x.app}/${x.key}`}><Link href={`/public/data/${x.app}/${x.key}`}>
      <span><b>{tx(x.title)}</b>{tx(x.about) && <span className="pu-i">{tx(x.about)}</span>}</span><span className="small">{t(LICENCES.find((l) => l.value === x.licence)?.label ?? "")}</span></Link></li>)}</ul>
      : <div className="wq-empty">{t("There is no open data yet")}</div>)}
  </Page>;
}
