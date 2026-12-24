"use client";
// Widgets for persona home pages (portal screens).
import { dueFirst, workCounts } from "@/lib/worklist";
import RoundLine, { useRounds } from "@/components/RoundLine";
import Link from "@/components/TLink";
import { useEffect } from "react";
import { api, Case, ProcessDef, WORK_CHANGED } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { dt, loopLabel, overdue } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { Status } from "./ui";
import { currentLang } from "@/lib/i18n";
import { linkable } from "@lowcode/ui/markup";
import { useNews } from "@/lib/news";
import type { Widget } from "@/lib/api";
import { NewsCards } from "./News";
import Icon from "@lowcode/ui/Icon";
import Picture from "@lowcode/ui/Picture";
import RichText from "@lowcode/ui/RichText";
import { useAround } from "./blocks/around";
import { Buttons, hasButtons } from "./blocks/parts";
import { DashboardView } from "./DashboardView";

type Item = NonNullable<Widget["items"]>[number];
/** A text of a block in the language of the reader (the other one when it is missing). */
export function pick(w: Widget | Item, k: "text" | "title"): string {
  const th = w[k] ?? "", en = (k === "text" ? w.textEn : w.titleEn) ?? "";
  return currentLang() === "th" ? th || en : en || th;
}
const Title = ({ w }: { w: Widget }) => (pick(w, "title") ? <h3>{pick(w, "title")}</h3> : null);

export const Heading = ({ w }: { w: Widget }) => <div className="pg-h"><h2>{pick(w, "title")}</h2>{pick(w, "text") && <p>{pick(w, "text")}</p>}</div>;
export const PictureBlock = ({ w }: { w: Widget }) => (w.image ? <figure className="pg-pic"><Picture file={w.image} alt={w.alt} />{pick(w, "text") && <figcaption className="small muted">{pick(w, "text")}</figcaption>}</figure> : null);

export function Links({ w }: { w: Widget }) {
  const inner = (x: Item) => <>{x.image ? <Picture file={x.image} className="tl-pic" /> : x.icon && <span className="tl-i"><Icon name={x.icon} size={24} /></span>}<b>{pick(x, "title")}</b>{pick(x, "text") && <span className="small muted">{pick(x, "text")}</span>}</>;
  return <div><Title w={w} /><div className="tiles">{(w.items ?? []).filter((x) => x.url && linkable(x.url)).map((x, i) => (x.url!.startsWith("/") ? <Link key={i} className="tile" href={x.url!}>{inner(x)}</Link>
    : <a key={i} className="tile" href={x.url} target="_blank" rel="noopener noreferrer">{inner(x)}</a>))}</div></div>;
}

export const Faq = ({ w }: { w: Widget }) => <div><Title w={w} />{(w.items ?? []).map((x, i) => <details key={i} className="faq"><summary>{pick(x, "title")}</summary><RichText text={pick(x, "text")} /></details>)}</div>;

export const Contact = ({ w }: { w: Widget }) => <div><Title w={w} /><dl className="kv">{(w.items ?? []).map((x, i) => [<dt key={"t" + i}>{pick(x, "title")}</dt>,
  <dd key={"d" + i}>{x.url && linkable(x.url) ? <a href={x.url}>{pick(x, "text") || x.url.replace(/^(mailto|tel):/, "")}</a> : pick(x, "text")}</dd>])}</dl></div>;

export function NewsBlock({ w }: { w: Widget }) {
  const s = useSession(), l = useNews(s?.id);
  const now = (l?.items ?? []).filter((n) => !n.older);
  if (!now.length) return null;
  return <div><h3>{pick(w, "title") || t("News")}</h3><NewsCards items={now.slice(0, w.count || 3)} />{l!.items.length > (w.count || 3) && <Link className="link" href="/news">{t("All news")} →</Link>}</div>;
}

export function DashboardBlock({ w, c, vars }: { w: Widget; c?: Case; vars?: Record<string, unknown> }) {
  const { outside } = useAround();
  return w.ref ? <DashboardView id={w.ref} match={w.match} c={c} vars={vars} panel={w.panel} title={pick(w, "title")} lines={w.look === "lines"} buttons={hasButtons(w, outside) ? <Buttons w={w} quiet /> : undefined} /> : null;
}

export function MyWork() {
  const s = useSession();
  const { data, error, reload } = useLoad(async () => ({ mine: await dueFirst(8, "mine"), queue: await dueFirst(8, "queue") }), [s?.id]);
  useEffect(() => { window.addEventListener(WORK_CHANGED, reload); return () => window.removeEventListener(WORK_CHANGED, reload); }, [reload]);
  // same split as the work list: assigned to me, and waiting in my role queues
  const mine = data?.mine.work ?? [], queued = data?.queue.work ?? [], n = data?.mine.counts;
  if (!data && error) return <div className="err tf-lost" role="alert"><span>{t("The work waiting for you could not be read")}</span><button type="button" className="btn-o" onClick={reload}>{t("Try again")}</button></div>;
  return (
    <div>
      {(mine.length > 0 || !queued.length) && <h3>{t("My work")} <span className="muted small">({n?.mine ?? 0})</span></h3>}
      {mine.length ? (
        <table className="tbl"><tbody>{mine.slice(0, 8).map((w) => (
          <tr key={w.id} className={overdue(w.dueAt) ? "late" : ""}>
            <td><Link href={`/work/${w.id}`}>{w.name}</Link>{loopLabel(w.input)}<div className="small muted">{w.caseTitle || w.caseNumber}</div></td>
            <td className="nw small">{w.dueAt ? dt(w.dueAt) : ""}</td>
          </tr>
        ))}</tbody></table>
      ) : data && !queued.length && <div className="muted small">{t("No work assigned to you")}</div>}
      {queued.length > 0 && <>
        {mine.length ? <h4 className="pw-h">{t("Waiting for someone in your team")} <span className="muted small">({n?.queue ?? 0})</span></h4>
          : <h3>{t("Waiting for someone in your team")} <span className="muted small">({n?.queue ?? 0})</span></h3>}
        <table className="tbl"><tbody>{queued.slice(0, mine.length ? 4 : 8).map((w) => (
          <tr key={w.id} className={overdue(w.dueAt) ? "late" : ""}>
            <td><Link href={`/work/${w.id}`}>{w.name}</Link>{loopLabel(w.input)}<div className="small muted">{w.caseTitle || w.caseNumber}</div></td>
            <td className="nw small">{w.dueAt ? dt(w.dueAt) : ""}</td>
          </tr>
        ))}</tbody></table>
      </>}
      <div className="bar">
        <Link href="/work" className="link">{t("All my work")} →</Link>
        {queued.length > 0 && <Link href="/work?view=queue" className="link">{t("All waiting work")} ({n?.queue ?? 0}) →</Link>}
      </div>
    </div>
  );
}

export function MyCases() {
  const { data } = useLoad(() => api.get<Case[]>("/api/cases?mine=1&limit=50"));
  return (
    <div>
      <h3>{t("My cases")}</h3>
      {(data ?? []).length ? (
        <table className="tbl"><tbody>{(data ?? []).slice(0, 8).map((c) => (
          <tr key={c.id}><td><Link href={`/cases/${c.id}`}>{c.title || c.number}</Link><div className="small muted">{c.number}</div></td><td>{c.status === "running" ? c.now?.[0]?.name ?? c.stageName ?? "" : ""}<div className="small muted">{c.status === "running" ? c.now?.[0]?.who ?? c.now?.[0]?.role ?? "" : ""}</div></td><td><Status s={c.status} /></td></tr>
        ))}</tbody></table>
      ) : data && <div className="muted small">{t("No cases yet")}</div>}
    </div>
  );
}

export function NewCase() {
  const { data } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const acc = useMyAccess();
  const rounds = useRounds();
  const types = (data ?? []).filter((p) => canCreate(acc, p.key));
  if (!types.length) return null;
  return (
    <div>
      <h3>{t("New case")}</h3>
      <div className="tiles">{types.map((p) => (
        <Link key={p.key} className={"tile" + (rounds?.[p.key] && !rounds[p.key].open.length ? " rd-off" : "")} href={`/cases/new?type=${encodeURIComponent(p.key)}`}>{p.name}<RoundLine s={rounds?.[p.key]} /></Link>
      ))}</div>
    </div>
  );
}

export function KPIs() {
  const { data: n } = useLoad(workCounts);
  return (
    <table className="tbl"><tbody>
      <tr><td>{t("Open work")}</td><td className="r">{n?.all ?? ""}</td></tr>
      <tr><td>{t("Due today")}</td><td className="r">{n?.today ?? ""}</td></tr>
      <tr><td>{t("Overdue")}</td><td className={"r" + (n?.late ? " late-t" : "")}>{n?.late ?? ""}</td></tr>
    </tbody></table>
  );
}
