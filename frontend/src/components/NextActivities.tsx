"use client";
// On a page: what goes on now and what comes next, with the days left.
import Link from "@/components/TLink";
import { showDate } from "@lowcode/ui/DateInput";
import { Activity, daysLeft, todayOf } from "@/lib/activities";
import { api, Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";
import { pick } from "./PortalWidgets";

export default function NextActivities({ w }: { w: Widget }) {
  useOrgNames();
  const { data, error } = useLoad(() => api.get<Activity[]>(`/api/activities/next?${new URLSearchParams({ calendar: w.ref ?? "", n: String(w.count ?? 3) })}`), [w.ref, w.count]);
  const today = todayOf();
  return <div><h3>{pick(w, "title") || t("Next activities")}</h3>
    {error ? <p className="small muted">{t("This calendar cannot be shown to you.")}</p> : data && (data.length ? <ul className="ac-next">{data.map((a) => { const left = daysLeft(a, today);
      return <li key={a.id}><div className="ac-n">{left ? <><b>{left}</b><span>{t("days left")}</span></> : <span className="tag">{t("Going on now")}</span>}</div>
        <div><b>{a.title}</b><div className="small muted">{showDate(a.from)}{a.to !== a.from && ` – ${showDate(a.to)}`}{a.org && `, ${orgNames[a.org] ?? a.org}`}</div>
          {a.process && <Link className="small" href={`/cases/new?type=${encodeURIComponent(a.process)}`}>{t("Open a new case")}</Link>}</div></li>; })}</ul> : <p className="small muted">{t("Nothing planned ahead")}</p>)}
    <Link className="link small" href={`/calendar${w.ref ? `?id=${encodeURIComponent(w.ref)}` : ""}`}>{t("The whole calendar")} →</Link></div>;
}
