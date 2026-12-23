"use client";
// Blocks of a page that tell people where they stand and what to do next: a
// number, a list, a notice with a last day, a button, steps, a greeting.
import CaseTable from "@lowcode/tables/CaseTable";
import Icon from "@lowcode/ui/Icon";
import { pick } from "./PortalWidgets";
import RichText from "@lowcode/ui/RichText";
import Link from "@/components/TLink";
import type { Dash, Result } from "@lowcode/dashboards/model";
import { api, type UserProfile, type Widget } from "@/lib/api";
import type { AppView } from "@/lib/app";
import { daysLeft, inTime, type Answer } from "@lowcode/tables/caselist";
import { fieldValue } from "@lowcode/core/format";
import { locale, t } from "@/lib/i18n";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";
import { periodDays, usePeriod } from "@/lib/period";
import { linkable } from "@lowcode/ui/markup";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";

/** The day here, as the server counts days: 2026-12-31. */
export const today = () => { const d = new Date(); return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10); };
/** Whether a block is shown today, and in the preview of an app to the role it is looked at with. */
export const shows = (w: Widget, app?: AppView | null) => inTime(w, today()) && (!app?.preview || app.all || !w.roles?.length || app.roles.some((r) => w.roles!.includes(r.key)));

const Go = ({ url, className, children }: { url: string; className?: string; children: React.ReactNode }) => (url.startsWith("/") ? <Link href={url} className={className}>{children}</Link>
  : <a href={url} className={className} target="_blank" rel="noopener noreferrer">{children}</a>);
const Closed = ({ w }: { w: Widget }) => <div><Head w={w} /><p className="muted small">{t(w.ref ? "This list is not open to you." : "Choose in the page builder what is shown here.")}</p></div>;
const Head = ({ w }: { w: Widget }) => (pick(w, "title") ? <h3>{pick(w, "title")}</h3> : null);

/** A saved list on a page: its first cases, and the way to all of them. */
export function ListBlock({ w }: { w: Widget }) {
  const year = usePeriod()?.year ?? 0, size = w.count || 5;
  const { data: a, error } = useLoad(async () => (w.ref ? api.post<Answer>("/api/case-lists/cases", { list: w.ref, year, size }) : undefined), [w.ref, year, size]);
  if (!w.ref || error) return <Closed w={w} />;
  if (!a) return null;
  const all = `/cases?list=${encodeURIComponent(w.ref)}`;
  return <div><div className="pg-dash"><h3>{pick(w, "title") || a.view.name} <span className="muted small">({a.total.toLocaleString()})</span></h3>{a.total > 0 && <Link className="link" href={all}>{t("Show all")} →</Link>}</div>
    {a.total ? <CaseTable a={a} dense /> : <p className="muted small">{t("There is nothing here now.")}</p>}</div>;
}

/** One number: how many cases a list has, what a column adds up to, or a figure of a dashboard. */
export function Tile({ w }: { w: Widget }) {
  const period = usePeriod(), year = period?.year ?? 0;
  const { data, error } = useLoad(async () => {
    if (!w.ref) return undefined;
    if (w.source !== "dashboard") {
      const a = await api.post<Answer>("/api/case-lists/cases", { list: w.ref, year, only: true, sum: w.figure || undefined });
      return { n: w.figure ? a.sums?.[w.figure] ?? 0 : a.total, amount: !!w.figure && a.columns?.find((c) => c.key === w.figure)?.type !== "number", name: a.view.name };
    }
    const d = await api.get<Dash>(`/api/dashboards/${w.ref}`);
    const p = d.widgets.find((x) => x.id === w.panel) ?? d.widgets.find((x) => x.type === "figures"), at = Number(w.figure) || 0, m = p?.measures?.[at];
    if (!p || !m) return undefined;
    const days = periodDays(period);
    const r = await api.post<Result>("/api/dashboards/query", { widget: p, filter: { days: d.days || 30, process: d.process || undefined, where: d.where, ...(days ? { from: new Date(days.from + "T00:00:00").toISOString(), to: new Date(days.to + "T23:59:59").toISOString() } : {}) } });
    const shown = (p.measures ?? []).filter((x) => !x.hide).indexOf(m);
    return { n: Number(r.rows[shown]?.[1] ?? 0), amount: !!r.cols?.[shown]?.money, name: m.label || p.title };
  }, [w.ref, w.source, w.panel, w.figure, year]);
  if (!w.ref || error) return <Closed w={w} />;
  const url = w.url || (w.source === "dashboard" ? `/dashboards/${encodeURIComponent(w.ref)}` : `/cases?list=${encodeURIComponent(w.ref)}`);
  const inner = <>{w.icon && <span className="nt-i"><Icon name={w.icon} size={24} /></span>}<span className="nt-t">{pick(w, "title") || data?.name || " "}</span><b className="nt-n">{data ? fieldValue(data.n, { type: data.amount ? "money" : "number" }) : " "}</b>{pick(w, "text") && <span className="small muted">{pick(w, "text")}</span>}</>;
  return linkable(url) ? <Go url={url} className={"nt" + (w.tone ? ` hl-${w.tone}` : "")}>{inner}</Go> : <div className={"nt" + (w.tone ? ` hl-${w.tone}` : "")}>{inner}</div>;
}

const showDay = (d: string) => new Date(d + "T00:00:00").toLocaleDateString(locale(), { dateStyle: "long" });
/** A notice across the page, with the day it is about and how many days are left. */
export function Banner({ w }: { w: Widget }) {
  const left = w.due ? daysLeft(w.due, today()) : undefined;
  return <div className={`bn hl-${w.tone || "blue"}`} role="note">
    {w.icon && <Icon name={w.icon} size={24} />}
    <div className="bn-b">{pick(w, "title") && <b>{pick(w, "title")}</b>}{pick(w, "text") && <RichText text={pick(w, "text")} />}
      {w.due && <span className="small">{t("Last day")}: {showDay(w.due)}</span>}</div>
    {left !== undefined && <span className={"bn-d" + (left < 0 ? " muted" : "")}>{left > 0 ? <><b>{left}</b> {t(left === 1 ? "day left" : "days left")}</> : t(left === 0 ? "Today is the last day" : "The time is over")}</span>}
    {w.url && linkable(w.url) && <Go url={w.url} className="btn">{w.alt || t("Open")}</Go>}
  </div>;
}

export const ButtonBlock = ({ w }: { w: Widget }) => (w.url && linkable(w.url) ? <div className="bb"><Go url={w.url} className="btn bb-b">{w.icon && <Icon name={w.icon} />}{pick(w, "title") || t("Open")}</Go>{pick(w, "text") && <p className="small muted">{pick(w, "text")}</p>}</div> : null);

/** What happens one after the other, numbered. */
export const Steps = ({ w }: { w: Widget }) => <div><Head w={w} /><ol className="stp">{(w.items ?? []).map((x, i) => <li key={i}><i aria-hidden>{x.icon ? <Icon name={x.icon} /> : i + 1}</i><div><b>{pick(x, "title")}</b>{pick(x, "text") && <p>{pick(x, "text")}</p>}
  {x.url && linkable(x.url) && <Go url={x.url} className="link">{t("Open")} →</Go>}</div></li>)}</ol></div>;

export function Greeting({ w }: { w: Widget }) {
  const s = useSession();
  useOrgNames();
  const { data: me } = useLoad(() => api.get<UserProfile>("/api/me/profile").catch(() => null), [s?.id]);
  if (!s) return null;
  const org = me?.organization ? orgNames[me.organization] ?? me.organization : "";
  return <div className="gr"><h2>{pick(w, "title") || t("Hello")} {s.name}</h2><p className="muted">{[org, new Date().toLocaleDateString(locale(), { dateStyle: "full" })].filter(Boolean).join(", ")}</p>{pick(w, "text") && <p>{pick(w, "text")}</p>}</div>;
}
