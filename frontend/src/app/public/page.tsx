"use client";
// The page of the organisation for everyone: what one can ask for, the way
// back to what one sent, and public news.
import { useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { NewsCards } from "@/components/News";
import RoundLine from "@/components/RoundLine";
import { Err, Page } from "@/components/ui";
import Link from "@/components/TLink";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { Offer, setMyCode, usePublicHome } from "@/lib/public";
import { plainText } from "@lowcode/ui/markup";
import { useSiteInstead } from "@/lib/site";
import { tenant } from "@/lib/tenant";
import { tx } from "@lowcode/core/text";

export default function PublicPage() {
  const { data, error } = usePublicHome();
  const { data: open } = useLoad(() => api.get<unknown[]>("/api/public/data").catch(() => []));
  const r = useRouter();
  const [code, setCode] = useState("");
  const [q, setQ] = useState("");
  // one app only: its site says all of this, and better
  const apps = [...new Set(data?.services.map((o) => o.app))], only = apps.length === 1 ? apps[0] : undefined, go = useSiteInstead(only, "");
  if (!data) return <Err e={error} />;
  if (only && go !== false) return null;
  const hit = data.services.filter((o) => !q.trim() || `${tx(o.title)} ${plainText(tx(o.intro))} ${tx(o.appName)}`.toLowerCase().includes(q.trim().toLowerCase()));
  const groups = new Map<string, Offer[]>();
  for (const o of hit) groups.set(tx(o.appName), [...(groups.get(tx(o.appName)) ?? []), o]);
  return (
    <Page title={t("Online services")}>
      <div className="pu-2">
        <div>
          {data.services.length > 8 && <input type="search" className="pu-q" placeholder={t("Search services")} aria-label={t("Search services")} value={q} onChange={(x) => setQ(x.target.value)} />}
          {[...groups].map(([g, os]) => <section key={g} className="pu-g">{groups.size > 1 && <h2>{g}</h2>}
            <ul className="pu-l">{os.map((o) => <li key={`${o.app}/${o.process}`}><Link href={`/public/s/${o.app}/${o.process}`}>
              <span><b>{tx(o.title)}</b>{tx(o.intro) && <span className="pu-i">{plainText(tx(o.intro).trim().split(/\n\s*\n/)[0])}</span>}</span>
              <span className="small"><RoundLine s={o.round} />{o.days ? `${t("Done within")} ${o.days} ${t("working days")}` : ""}</span></Link></li>)}</ul></section>)}
          {!hit.length && <p className="muted">{t(data.services.length ? "No service fits these words" : "No online service is open yet")}</p>}
        </div>
        <section className="card pu-t">
          <h2>{t("Follow my request")}</h2>
          <form onSubmit={(x) => { x.preventDefault(); if (code.trim()) { setMyCode(code.trim()); r.push("/public/track"); } }}>
            <label className="fld"><span className="fld-l">{t("Code you got when you sent it")}</span>
              <input className="mono" autoComplete="off" spellCheck={false} placeholder="XXXX-XXXX-XXXX" value={code} onChange={(x) => setCode(x.target.value.toUpperCase())} /></label>
            <button className="btn" disabled={!code.trim()}>{t("Open")}</button>
          </form>
          <p className="small mt"><Link href="/public/verify">{t("Check a letter")}</Link></p>
          {!!open?.length && <p className="small"><Link href="/public/data">{t("Open data")}</Link></p>}
        </section>
      </div>
      {data.news.length > 0 && <section className="pu-n"><div className="pu-nh"><h2>{t("News")}</h2><a className="small" href={`/${tenant()}/api/public/news.rss`}>RSS</a></div>
        <NewsCards items={data.news.slice(0, 8)} at="/public/news" /></section>}
    </Page>
  );
}
