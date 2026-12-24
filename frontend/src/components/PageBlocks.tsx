"use client";
// Blocks of a page that tell people where they stand and what to do next: a
// number, a list, a notice with a last day, a button, steps, a greeting.
import CaseTable from "@lowcode/tables/CaseTable";
import Icon from "@lowcode/ui/Icon";
import { Buttons } from "./blocks/parts";
import { useRoundsHere } from "./blocks/around";
import { pick } from "./PortalWidgets";
import RichText from "@lowcode/ui/RichText";
import Link from "@/components/TLink";
import { say } from "@lowcode/dashboards/figures";
import type { Dash, Result } from "@lowcode/dashboards/model";
import { inWords } from "@lowcode/dashboards/words";
import { api, type UserProfile, type Widget } from "@/lib/api";
import type { AppView } from "@/lib/app";
import { daysLeft, inTime, type Answer } from "@lowcode/tables/caselist";
import { fieldValue } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { locale, t } from "@/lib/i18n";
import { roundDays } from "@/lib/rounds";
import { figureOf, firstName, greet, sumsOf, type ListSums, type Told } from "@/lib/tile";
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
  const all = `/cases?list=${encodeURIComponent(w.all || w.ref)}`;
  return <div><div className="pg-dash bk-h"><h3>{pick(w, "title") || a.view.name}{w.look !== "plain" && <> <span className="muted small">({a.total.toLocaleString()})</span></>}</h3>{(a.total > 0 || w.all) && <Link className="link" href={all}>{t("Show all")} →</Link>}</div>
    {a.total ? <CaseTable a={a} dense /> : <p className={"muted small" + (tx(w.empty) ? " pg-nil" : "")}>{tx(w.empty) || t("There is nothing here now.")}</p>}</div>;
}

type Figures = { name: string; first: Told; also?: Told };
/** One number: how many cases a list has, what a column adds up to, or a figure of a dashboard; and a second one under it. */
export function Tile({ w }: { w: Widget }) {
  const period = usePeriod(), year = period?.year ?? 0;
  const also = w.also;
  const { data, error } = useLoad(async (): Promise<Figures | undefined> => {
    if (!w.ref) return undefined;
    if (w.source !== "dashboard") {
      const of = sumsOf(w), as = await Promise.all(of.map((sum) => api.post<Answer>("/api/case-lists/cases", { list: w.ref, year, only: true, sum: sum || undefined })));
      const told = (figure?: string, decimals?: number) => figureOf(as[Math.max(0, of.indexOf(figure || ""))] as ListSums, figure, decimals);
      return { first: told(w.figure), also: also && told(also.figure, also.decimals), name: as[0].view.name };
    }
    const d = inWords(await api.get<Dash>(`/api/dashboards/${w.ref}`));
    const p = d.widgets.find((x) => x.id === w.panel) ?? d.widgets.find((x) => x.type === "figures"), at = Number(w.figure) || 0, m = p?.measures?.[at];
    if (!p || !m) return undefined;
    const days = periodDays(period);
    const r = await api.post<Result>("/api/dashboards/query", { widget: p, filter: { days: d.days || 30, process: d.process || undefined, where: d.where, ...(days ? { from: new Date(days.from + "T00:00:00").toISOString(), to: new Date(days.to + "T23:59:59").toISOString() } : {}) } });
    const row = (x?: typeof m) => (x ? (p.measures ?? []).filter((y) => !y.hide).indexOf(x) : -1), shown = row(m), two = also?.figure ? row(p.measures?.[Number(also.figure)]) : -1;
    const n = Number(r.rows[shown]?.[1] ?? 0), n2 = Number(r.rows[two]?.[1] ?? 0), f = p.measures?.[Number(also?.figure)]?.format, c = r.cols?.[two];
    return { first: { n, text: fieldValue(n, { type: r.cols?.[shown]?.money ? "money" : "number" }) }, name: m.label || p.title,
      also: two < 0 ? undefined : { n: n2, text: say(n2, { ...f, money: c?.money, decimals: also?.decimals ?? f?.decimals }, c?.format === "percent") } };
  }, [w.ref, w.source, w.panel, w.figure, also?.figure, also?.decimals, year]);
  if (!w.ref || error) return <Closed w={w} />;
  const url = w.url || (w.source === "dashboard" ? `/dashboards/${encodeURIComponent(w.ref)}` : `/cases?list=${encodeURIComponent(w.ref)}`);
  const inner = <>{w.icon && <span className="nt-i"><Icon name={w.icon} size={24} /></span>}<span className="nt-t">{pick(w, "title") || data?.name || " "}</span><b className="nt-n">{data ? data.first.text : " "}{data?.first.unit && <small> {data.first.unit}</small>}</b>
    {also && data?.also && <span className="nt-2">{tx(also.label)} {data.also.text}{data.also.unit && ` ${data.also.unit}`}</span>}{pick(w, "text") && <span className="small muted">{pick(w, "text")}</span>}</>;
  const cls = "nt" + (w.icon ? " nt-pic" : "") + (w.look === "figure" ? " nt-f" : "") + (w.tone ? ` hl-${w.tone}` : "");
  return linkable(url) ? <Go url={url} className={cls}>{inner}</Go> : <div className={cls}>{inner}</div>;
}

const showDay = (d: string) => new Date(d + "T00:00:00").toLocaleDateString(locale(), { dateStyle: "long" });
/** The open round of a case type: its name, its days and what the block says besides. Without one the block is not there. */
function RoundBanner({ w }: { w: Widget }) {
  const r = useRoundsHere()?.[w.round!]?.open[0], text = pick(w, "text");
  if (!r) return null;
  return <div className={`bn bn-r hl-${w.tone || "blue"}`} role="note">
    {w.icon && <Icon name={w.icon} />}
    <div className="bn-b"><b>{r.name}</b> · {roundDays(r)}{text && <> · <RichText text={text} /></>}</div>
    {w.url && linkable(w.url) && <Go url={w.url} className="btn">{w.alt || t("Open")}</Go>}
  </div>;
}

/** A notice across the page, with the day it is about and how many days are left. */
export const Banner = ({ w }: { w: Widget }) => (w.round ? <RoundBanner w={w} /> : <Notice w={w} />);
function Notice({ w }: { w: Widget }) {
  const left = w.due ? daysLeft(w.due, today()) : undefined, title = pick(w, "title"), text = pick(w, "text"), slim = w.look === "slim"; // in one line, like the open round
  return <div className={`bn${slim ? " bn-r" : ""} hl-${w.tone || "blue"}`} role="note">
    {w.icon && <Icon name={w.icon} size={slim ? undefined : 24} />}
    <div className="bn-b">{title && <b>{title}</b>}{slim && title && text && " · "}{text && <RichText text={text} />}
      {slim && w.due && (title || text) && " · "}{w.due && <span className="small">{t("Last day")}: {showDay(w.due)}</span>}</div>
    {left !== undefined && <span className={"bn-d" + (left < 0 ? " muted" : "")}>{left > 0 ? <><b>{left}</b> {t(left === 1 ? "day left" : "days left")}</> : t(left === 0 ? "Today is the last day" : "The time is over")}</span>}
    {w.url && linkable(w.url) && <Go url={w.url} className="btn">{w.alt || t("Open")}</Go>}
  </div>;
}

export const ButtonBlock = ({ w }: { w: Widget }) => (w.url && linkable(w.url) ? <div className="bb"><Go url={w.url} className="btn bb-b">{w.icon && <Icon name={w.icon} />}{pick(w, "title") || t("Open")}</Go>{pick(w, "text") && <p className="small muted">{pick(w, "text")}</p>}</div> : null);

/** What happens one after the other: a numbered list, or a row of steps with their pictures. */
export const Steps = ({ w }: { w: Widget }) => (w.look === "plain" ? <div>{pick(w, "title") && <div className="pg-dash bk-h"><h3>{pick(w, "title")}</h3></div>}
  <ol className="stp-p">{(w.items ?? []).map((x, i) => <li key={i}>{x.url && linkable(x.url) ? <Go url={x.url} className="link">{pick(x, "title")}</Go> : pick(x, "title")}{pick(x, "text") && <span className="small muted">{pick(x, "text")}</span>}</li>)}</ol><Buttons w={w} /></div>
  : <div><Head w={w} /><ol className="stp">{(w.items ?? []).map((x, i) => <li key={i}><i aria-hidden>{x.icon ? <Icon name={x.icon} /> : i + 1}</i><div><b>{pick(x, "title")}</b>{pick(x, "text") && <p>{pick(x, "text")}</p>}
  {x.url && linkable(x.url) && <Go url={x.url} className="link">{t("Open")} →</Go>}</div></li>)}</ol><Buttons w={w} /></div>);

export function Greeting({ w }: { w: Widget }) {
  const s = useSession();
  useOrgNames();
  const { data: me } = useLoad(() => api.get<UserProfile>("/api/me/profile").catch(() => null), [s?.id]);
  if (!s) return null;
  const org = me?.organization ? orgNames[me.organization] ?? me.organization : "";
  const title = pick(w, "title");
  // on the ground of the page: where one is, and one line that greets
  if (w.look === "plain") return <div className="gr gr-p">{org && <p className="muted">{org}</p>}<h2>{title.includes("{first}") ? greet(title, firstName(s.name)) : `${title || t("Hello")} ${s.name}`}</h2>{pick(w, "text") && <p>{pick(w, "text")}</p>}</div>;
  return <div className="gr"><h2>{title.includes("{first}") ? greet(title, firstName(s.name)) : `${title || t("Hello")} ${s.name}`}</h2><p className="muted">{[org, new Date().toLocaleDateString(locale(), { dateStyle: "full" })].filter(Boolean).join(", ")}</p>{pick(w, "text") && <p>{pick(w, "text")}</p>}</div>;
}
