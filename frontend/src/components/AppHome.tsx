"use client";
// The first page of an app for which nobody made one: what waits for me today,
// the one thing to press, the figures that matter, my work, and the news.
import { dueFirst } from "@/lib/worklist";
import { useEffect } from "react";
import Link from "@/components/TLink";
import { api, Work, WORK_CHANGED } from "@/lib/api";
import { canCreate, useMyAccess } from "@/lib/access";
import { menuHref, tx, type AppView } from "@/lib/app";
import { saysToday } from "@/lib/homefacts";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { useNews } from "@/lib/news";
import { usePeriod } from "@/lib/period";
import { dueWords } from "@/lib/when";
import { loopLabel } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import type { Answer } from "@lowcode/tables/caselist";
import CaseTable from "@lowcode/tables/CaseTable";
import Sent from "@lowcode/forms/Sent";
import { NewsCards } from "./News";
import Nothing from "./Nothing";
import { Page } from "./ui";

const MOST = 6;

export default function AppHome({ app, name, me, flash }: { app: AppView; name: string; me: string; flash?: string }) {
  const r = useRouter(), acc = useMyAccess(), year = usePeriod()?.year ?? 0, news = useNews(me);
  const { data: work, error: noWork, reload } = useLoad(() => dueFirst(MOST), [app.key]);
  useEffect(() => { window.addEventListener(WORK_CHANGED, reload); return () => window.removeEventListener(WORK_CHANGED, reload); }, [reload]);
  const ask = (x: object) => api.post<Answer>("/api/case-lists/cases", { columns: ["title", "status", "updatedAt"], sortBy: "updatedAt", sortDesc: true, year, ...x });
  const { data: cases, error: noCases, reload: readCases } = useLoad(async () => ({ last: await ask({ size: 5 }), running: await ask({ filters: [{ field: "status", op: "eq", value: "running" }], only: true }) }), [app.key, year]);
  // never shown as "nothing waits": that would be read as true
  const lost = (what: string, again: () => void) => <div className="err tf-lost" role="alert"><span>{t(what)}</span><button type="button" className="btn-o" onClick={again}>{t("Try again")}</button></div>;
  if (!work && noWork) return <Page title={name}>{lost("The work waiting for you could not be read", reload)}</Page>;
  if (!work || (!cases && !noCases)) return null;

  // what can be opened: as the menu names it, else by the name of the micro app
  const open = app.parts.filter((p) => p.create && canCreate(acc, p.process)).map((p) => {
    const m = app.menu.find((x) => x.kind === "new" && x.ref === p.process);
    return { name: p.name, href: m ? menuHref(m) : `/cases/new?type=${encodeURIComponent(p.process)}`, label: tx(m?.label) || `${t("New")}: ${p.name}` };
  });
  const f = work.counts, first = work.work, said = saysToday(f), fresh = (news?.items ?? []).filter((n) => !n.older).slice(0, 3);
  const next = () => api.post<Work>("/api/work/next").then((x) => r.push(`/work/${x.id}`)).catch(() => r.push("/work"));
  const list = app.menu.find((m) => m.kind === "cases") ?? app.menu.find((m) => m.kind === "list"), all = list ? menuHref(list) : "/cases";
  const bare = !f.all && !!cases && !cases.last.total;
  const line = said === "late" ? <><b>{f.late}</b> {t("of your work is past its due time. Start there.")}</> : said === "today" ? <><b>{f.today}</b> {t("of your work is due today.")}</> : said === "some" ? t("Nothing is urgent. The work below waits for you.") : t("Nothing waits for you right now.");
  const under = !!cases?.running.total && <Link href={all}>{t("Cases in progress")} {cases.running.total.toLocaleString()}</Link>;
  return (
    <Page title={f.all ? `${t("Work waiting for you")} ${f.all.toLocaleString()} ${t("items")}` : t("Nothing is waiting for you")} actions={<>
      {open.length > 0 && !bare && <Link className={f.all ? "btn-o" : "btn"} href={open[0].href}>{open[0].label}</Link>}
      {f.all > 0 && <button type="button" className="btn" onClick={next}>{t("Get next work")}</button>}</>}>
      {(f.all > 0 || under) && <p className="ah-say">{f.all > 0 && <span>{line}</span>}{under}</p>}
      {flash && <Sent line title={flash} />}
      {bare ? <Nothing title={t("Nothing has been opened here yet")} actions={open.map((o, i) => <Link key={o.href} className={i ? "btn-o" : "btn"} href={o.href}>{o.label}</Link>)}>
        {t(open.length ? "Open the first case. What waits for you, and how everything stands, is shown on this page from then on." : "As soon as work comes to you, it is shown on this page.")}</Nothing>
        : null}
      {!bare && <div className={"ah-cols" + (fresh.length || open.length > 1 ? "" : " ah-one")}>
        <div>
          {first.length > 0 && <section className="ah-sec"><header><h2>{t("My work")}</h2>{f.all > first.length && <Link href="/work">{t("See all")} ({f.all})</Link>}</header>
            <ul className="ah-work">{first.map((w) => { const due = w.dueAt ? dueWords(w.dueAt) : undefined; return <li key={w.id}><Link href={`/work/${w.id}`}>
              <span className="ah-w"><b>{w.caseTitle || w.caseNumber}</b><small>{w.name}{loopLabel(w.input, w.assignee)}{w.note && <em>{t("Sent back to be corrected")}</em>}</small></span>
              <span className={"ah-due" + (due?.tone ? ` ${due.tone}` : "")}>{due?.text ?? t("No due time")}</span></Link></li>; })}</ul></section>}
          {noCases && !cases && lost("The cases could not be read", readCases)}
          {!!cases?.last.rows.length && <section className="ah-sec"><header><h2>{t("Last changed")}</h2><Link href={all}>{t("See all")} ({cases.last.total.toLocaleString()})</Link></header><CaseTable a={cases.last} dense /></section>}
        </div>
        {(fresh.length > 0 || open.length > 1) && <aside>
          {open.length > 1 && <section className="ah-sec"><header><h2>{t("Open a new case")}</h2></header><ul className="ah-new">{open.map((o) => <li key={o.href}><Link href={o.href}>{o.name}</Link></li>)}</ul></section>}
          {fresh.length > 0 && <section className="ah-sec"><header><h2>{t("News")}</h2>{(news?.items.length ?? 0) > fresh.length && <Link href="/news">{t("All news")}</Link>}</header><NewsCards items={fresh} /></section>}
        </aside>}
      </div>}
    </Page>
  );
}
