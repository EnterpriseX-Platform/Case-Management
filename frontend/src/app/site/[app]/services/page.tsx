"use client";
// Every service of the site, to search through when there are many.
import { useState } from "react";
import { Nothing, ServiceRows, SitePage } from "@/components/site/parts";
import { t } from "@/lib/i18n";
import { useSite } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import { plainText } from "@lowcode/ui/markup";

export default function Services() {
  const { site } = useSite(), [q, setQ] = useState("");
  if (!site) return null;
  const word = q.trim().toLowerCase(), hit = site.services.filter((o) => !word || `${tx(o.title)} ${plainText(tx(o.intro))}`.toLowerCase().includes(word));
  return <SitePage title={t("Online services")} intro={site.services.length ? t("Choose what you want to ask for. Each one says what it needs before you begin.") : undefined}>
    {site.services.length > 6 && <input type="search" className="st-q" placeholder={t("Search services")} aria-label={t("Search services")} value={q} onChange={(x) => setQ(x.target.value)} />}
    {hit.length ? <ServiceRows services={hit} /> : <Nothing title={t(site.services.length ? "No service fits these words" : "No online service is open yet")}>{!site.services.length && <p>{t("When one opens, it stands here.")}</p>}</Nothing>}
  </SitePage>;
}
