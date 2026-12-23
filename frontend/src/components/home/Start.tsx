"use client";
// The first page as it is when nobody made one: what to do first on the left,
// what one can begin and open on the right. With no work it says so once and
// shows where one's own requests stand.
import { useEffect, useMemo } from "react";
import Link from "@/components/TLink";
import Nothing from "@/components/Nothing";
import RoundLine, { useRounds } from "@/components/RoundLine";
import { Status } from "@/components/ui";
import { canCreate, useMyAccess } from "@/lib/access";
import { api, Case, ProcessDef, Work, WORK_CHANGED } from "@/lib/api";
import { MyApp, tx } from "@/lib/app";
import type { Recent } from "@/lib/recent";
import { withTenant } from "@/lib/tenant";
import { nameWords } from "@/lib/words";
import { dueWords } from "@/lib/when";
import { writeQueue } from "@/lib/workQueue";
import { dt, loopLabel } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";

const SHOWN = 7;
/** What is due first stands first; without a day at the end, the oldest of them first. */
export const byDue = (a: Work, b: Work) => (a.dueAt ?? "9").localeCompare(b.dueAt ?? "9") || a.createdAt.localeCompare(b.createdAt);

function WorkRows({ list, all, more }: { list: Work[]; all: string; more: string }) {
  return <><ul className="hm-l">{list.slice(0, SHOWN).map((w) => { const d = w.dueAt ? dueWords(w.dueAt) : undefined; return (
    <li key={w.id}><Link href={`/work/${w.id}`} onClick={() => writeQueue(list.map((x) => x.id))}>
      <span><b>{w.caseTitle || w.caseNumber}</b><span>{w.name}{loopLabel(w.input)}</span></span>
      {d && <span className={"hm-d" + (d.tone ? ` due-${d.tone}` : "")} title={dt(w.dueAt)}>{d.text}</span>}</Link></li>); })}</ul>
    {list.length > SHOWN && <Link className="link hm-all" href={all}>{more} ({list.length})</Link>}</>;
}

function Mine({ list }: { list: Case[] }) {
  const some = [...list].sort((a, b) => Number(b.status === "running") - Number(a.status === "running") || b.updatedAt.localeCompare(a.updatedAt)).slice(0, 5);
  return <section className="card hm-b"><h2>{t("Requests I opened")}</h2>
    <ul className="hm-l">{some.map((c) => { const now = c.status === "running" ? c.now?.[0] : undefined, by = nameWords(now?.who) || nameWords(now?.role); return (
      <li key={c.id}><Link href={`/cases/${c.id}`}><span><b>{c.title || c.number}</b><span>{now ? <>{now.name}{by && ` (${by})`}</> : c.number}</span></span><Status s={c.status} /></Link></li>); })}</ul>
    {list.length > some.length && <Link className="link hm-all" href="/cases?list=mine">{t("All requests I opened")}</Link>}</section>;
}

export default function Start({ me, work, again, apps, last }: { me: string; work: Work[]; again: () => void; apps: MyApp[]; last: Recent[] }) {
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]));
  const { data: cases } = useLoad(() => api.get<Case[]>("/api/cases?mine=1&limit=50").catch(() => [] as Case[]));
  const acc = useMyAccess(), rounds = useRounds();
  useEffect(() => { window.addEventListener(WORK_CHANGED, again); return () => window.removeEventListener(WORK_CHANGED, again); }, [again]);
  const sorted = useMemo(() => [...work].sort(byDue), [work]);
  const mine = sorted.filter((w) => w.assignee === me), team = sorted.filter((w) => !w.assignee);
  const types = (procs ?? []).filter((p) => canCreate(acc, p.key));
  if (!procs || !cases || !acc) return null;
  const side = types.length > 0 || apps.length > 0 || last.length > 0;
  return (
    <div className={"hm" + (side ? "" : " hm-1")}>
      <div className="hm-m">
        {mine.length > 0 && <section className="card hm-b"><h2>{t("Do these first")}</h2><WorkRows list={mine} all="/work" more={t("All my work")} /></section>}
        {team.length > 0 && <section className="card hm-b"><h2>{t("Waiting for someone in your team")}</h2>{!mine.length && <p className="muted">{t("Nobody has taken these yet. Open one to take it.")}</p>}<WorkRows list={team} all="/work?view=queue" more={t("All waiting work")} /></section>}
        {!work.length && <Nothing title={t("Nothing is waiting for you")} actions={<Link className="link" href="/cases">{t("Look at the cases")}</Link>}>{t("When somebody gives you a step or a case comes to your team, it stands here and you get a notification.")}</Nothing>}
        {cases.length > 0 && <Mine list={cases} />}
      </div>
      {side && <aside className="hm-r">
        {types.length > 0 && <section><h2>{t("Start a new request")}</h2><ul className="hm-n2">{types.slice(0, 8).map((p) => (
          <li key={p.key}><Link className={rounds?.[p.key] && !rounds[p.key].open.length ? "rd-off" : ""} href={`/cases/new?type=${encodeURIComponent(p.key)}`}><span>{p.name}<RoundLine s={rounds?.[p.key]} /></span></Link></li>))}</ul>
          {types.length > 8 && <Link className="link hm-all" href="/cases/new">{t("All kinds of requests")}</Link>}</section>}
        {apps.length > 0 && <section><h2>{t("Apps")}</h2><ul className="hm-n2">{apps.map((a) => (
          <li key={a.key}><a href={withTenant(`/a/${a.key}/home`)}><span>{tx(a.name)}</span>
            {a.work > 0 && <span className="hm-c"><span className="sr">{t("Work waiting for you")} </span>{a.work}</span>}</a></li>))}</ul></section>}
        {last.length > 0 && <section><h2>{t("Used lately")}</h2><ul className="hm-u">{last.map((x) => <li key={x.href}><Link href={x.href}>{t(x.label)}</Link></li>)}</ul></section>}
      </aside>}
    </div>
  );
}
