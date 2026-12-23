"use client";
// Which release of which app is in use, over all organisations. Releases are
// data of an organisation: they go back on the page of the app, not here.
import { useState } from "react";
import Nothing from "@/components/Nothing";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import { currentLang, t } from "@/lib/i18n";
import { LiveApps, put } from "@/lib/runtime";

export default function AppReleases() {
  const { data: d, error } = useLoad(() => api.get<LiveApps>("/api/platform/runtime/apps")), [q, setQ] = useState("");
  if (!d) return error ? <Err e={error} /> : <p className="muted" role="status">{t("Loading…")}</p>;
  const name = (x: LiveApps["items"][0]) => (typeof x.name === "string" ? x.name : x.name[currentLang()] || x.name.th || x.name.en) || x.app, org = (k: string) => d.tenants.find((x) => x.key === k)?.name || k;
  const fit = d.items.filter((x) => `${name(x)} ${x.app} ${org(x.tenant)} ${x.tenant}`.toLowerCase().includes(q.trim().toLowerCase())), none = d.tenants.filter((x) => !d.items.some((y) => y.tenant === x.key));
  if (!d.items.length) return <Nothing title={t("No app is in use yet")}>{t("An app stands here once an organisation has published it.")}</Nothing>;
  return <>
    <p className="muted ru-intro">{t("These are the apps the organisations made. An app goes back to an earlier release on its own page; whoever opens it signs in to that organisation.")}</p>
    {d.items.length > 10 && <div className="ru-tools"><input type="search" aria-label={t("Search an app or an organisation")} placeholder={t("Search an app or an organisation")} value={q} onChange={(x) => setQ(x.target.value)} /></div>}
    <div className="tbl-fit"><table className="tbl ru-t">
      <thead><tr><th>{t("App")}</th><th>{t("Organisation")}</th><th>{t("Release")}</th><th>{t("In use since")}</th><th>{t("Who and why")}</th></tr></thead>
      <tbody>{fit.map((x) => <tr key={`${x.tenant}/${x.app}`}><td><a href={x.path}>{name(x)}</a><span className="small muted ru-tech">{x.app}</span></td><td data-l={t("Organisation")}>{org(x.tenant)}</td>
        <td data-l={t("Release")}>{x.release}{x.status === "paused" && <span className="small muted ru-tech">{t("closed for now")}</span>}{x.back ? <span className="small muted ru-tech">{put(t("gone back from a later one, the last is {n}"), { n: x.last })}</span> : x.last > x.release && <span className="small muted ru-tech">{put(t("release {n} is made and not in use"), { n: x.last })}</span>}</td>
        <td data-l={t("In use since")}>{x.since ? dt(x.since) : "-"}</td><td data-l={t("Who and why")}>{x.by || "-"}{x.note && <span className="small muted ru-tech">{x.note}</span>}</td></tr>)}</tbody>
    </table></div>
    {!fit.length && <p className="muted" role="status">{t("Nothing fits this search.")}</p>}
    {none.length > 0 && !q && <p className="small muted">{put(t("No app in use yet: {names}"), { names: none.map((x) => x.name || x.key).join(", ") })}</p>}
  </>;
}
