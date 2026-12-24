"use client";
// The open data of this app.
import { Nothing, SitePage } from "@/components/site/parts";
import Link from "@/components/TLink";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { LICENCES, OpenTable } from "@/lib/datasets";
import { t } from "@/lib/i18n";
import { useSite } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

export default function OpenData() {
  const { site } = useSite(), { data, error } = useLoad(() => api.get<OpenTable[]>("/api/public/data"));
  if (!site) return null;
  const mine = (data ?? []).filter((x) => x.app === site.app || (!!site.appId && x.appId === site.appId));
  return <SitePage title={t("Open data")} intro={t("Figures anybody may take and use.")}><Err e={error} />
    {mine.length ? <ul className="st-rows">{mine.map((x) => <li key={x.key}><Link href={`/data/${encodeURIComponent(x.key)}`}><span><b>{tx(x.title)}</b>{tx(x.about) && <span>{tx(x.about)}</span>}</span><small>{t(LICENCES.find((l) => l.value === x.licence)?.label ?? "")}</small></Link></li>)}</ul>
      : data && <Nothing title={t("There is no open data yet")} />}</SitePage>;
}
