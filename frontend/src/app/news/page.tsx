"use client";
// News: what is current first, older news on request. Those who write or
// approve have their list on the same page.
import { useState } from "react";
import Link from "@/components/TLink";
import { NewsCards, newsState } from "@/components/News";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { NewsRow, useNews } from "@/lib/news";
import { useSearchParams } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";

export default function News() {
  const s = useSession();
  const l = useNews(s?.id);
  const [write, setWrite] = useState(useSearchParams().get("view") === "write");
  const [older, setOlder] = useState(false);
  const [cat, setCat] = useState("");
  if (!l) return null;
  const cats = Array.from(new Set(l.items.map((n) => n.category).filter(Boolean))) as string[];
  const fits = l.items.filter((n) => !cat || n.category === cat);
  const now = fits.filter((n) => !n.older), old = fits.filter((n) => n.older);
  return (
    <Page title={t("News")} actions={l.mayWrite && <Link className="btn" href="/news/edit/new">{t("Write news")}</Link>}>
      {(l.mayWrite || l.mayApprove) && <div className="tabs" role="tablist">
        <button role="tab" aria-selected={!write} className={!write ? "on" : ""} onClick={() => setWrite(false)}>{t("As people see it")}</button>
        <button role="tab" aria-selected={write} className={write ? "on" : ""} onClick={() => setWrite(true)}>{t("Drafts and approval")}{l.waiting ? ` (${l.waiting})` : ""}</button>
      </div>}
      {write ? <Drafts /> : <>
        {cats.length > 1 && <div className="wq-chips nw-cats">{["", ...cats].map((c) => <button key={c} className={"wq-chip" + (cat === c ? " on" : "")} aria-pressed={cat === c} onClick={() => setCat(c)}>{c || t("All")}</button>)}</div>}
        {now.length ? <NewsCards items={now} /> : <Nothing title={t("No news right now")} actions={l.mayWrite && <Link className="btn" href="/news/edit/new">{t("Write news")}</Link>}>{t("What the organisation tells everybody stands here, the newest first.")}</Nothing>}
        {old.length > 0 && (older ? <><h3 className="mt2">{t("Older news")}</h3><ul className="nw-old">{old.map((n) => <li key={n.id}><Link href={`/news/${n.id}`}>{tx(n.title)}</Link> <span className="small muted">{date(n.at)}</span></li>)}</ul></>
          : <div className="bar"><button className="link" onClick={() => setOlder(true)}>{t("Older news")} ({old.length})</button></div>)}
      </>}
    </Page>
  );
}

function Drafts() {
  const { data, error } = useLoad(() => api.get<NewsRow[]>("/api/news-drafts"));
  if (!data) return <Err e={error} />;
  if (!data.length) return <Nothing title={t("Nothing written yet")} actions={<Link className="btn" href="/news/edit/new">{t("Write news")}</Link>}>{t("Drafts and what waits for approval stand here until they are shown to everybody.")}</Nothing>;
  const first = (r: NewsRow) => (r.state === "review" ? 0 : r.state === "draft" ? 1 : 2);
  return <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Title")}</th><th>{t("Status")}</th><th>{t("By")}</th><th>{t("Updated")}</th></tr></thead>
    <tbody>{data.slice().sort((a, b) => first(a) - first(b)).map((r) => <tr key={r.id}><td><Link href={`/news/edit/${r.id}`}>{tx(r.draft.title)}</Link></td><td>{newsState(r)}</td><td>{r.authorName || "-"}</td><td className="small nw">{dt(r.updatedAt)}</td></tr>)}</tbody></table></div>;
}
