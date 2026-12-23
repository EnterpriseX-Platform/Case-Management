"use client";
// How news looks: cards, one article, the bar above every page.
import Link from "@/components/TLink";
import { tx } from "@/lib/app";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import type { FileRef } from "@/lib/api";
import { calling, NewsItem, NewsList, NewsRow } from "@/lib/news";
import { openFile } from "@lowcode/forms/Files";
import Picture from "@lowcode/ui/Picture";
import RichText from "@lowcode/ui/RichText";

export function NewsCards({ items, at = "/news" }: { items: NewsItem[]; at?: string }) {
  return <div className="nw-g">{items.map((n) => (
    <Link key={n.id} href={`${at}/${n.id}`} className={"nw-c" + (n.read || at !== "/news" ? "" : " new")}>
      <Picture file={n.image} alt={n.imageAlt} />
      <div className="nw-t"><div className="small muted">{date(n.at)}{n.category && <>, {n.category}</>}{n.urgent && <>, <b className="late-t">{t("Urgent")}</b></>}{n.pinned && <>, {t("Pinned")}</>}</div>
        <b>{tx(n.title)}</b>{tx(n.summary) && <p>{tx(n.summary)}</p>}
        {n.mustRead && !n.acked && at === "/news" && <span className="tag">{t("Please confirm that you have read this")}</span>}</div>
    </Link>))}</div>;
}

export function NewsText({ n, open = openFile }: { n: Omit<NewsItem, "id">; open?: (f: FileRef) => Promise<void> }) {
  return <article className="card nw-art">
    <div className="small muted">{date(n.at)}{n.category && <>, {n.category}</>}</div>
    {tx(n.summary) && <p className="nw-sum">{tx(n.summary)}</p>}
    <Picture file={n.image} alt={n.imageAlt} />
    <RichText text={tx(n.body)} />
    {!!n.files?.length && <><h4>{t("Attachments")}</h4><ul className="file-refs">{n.files.map((f) => <li key={f.id}><button className="link" onClick={() => open(f).catch(() => {})}>{f.name}</button></li>)}</ul></>}
  </article>;
}

export const newsState = (r: NewsRow) => {
  const at = Date.now(), v = r.live;
  const shown = !v ? "" : v.from && Date.parse(v.from) > at ? `${t("Shown from")} ${dt(v.from)}` : v.to && Date.parse(v.to) <= at ? t("Older news") : t("Shown now");
  const waits = r.state === "review" ? t("Waits for approval") : r.state === "draft" ? (r.reason ? t("Returned for changes") : v ? t("Has changes not sent yet") : t("Draft")) : "";
  return [shown, waits].filter(Boolean).join(", ");
};


/** One line above every page for what is urgent or must be confirmed. */
export function NewsBar({ l }: { l?: NewsList }) {
  const [n, ...more] = calling(l);
  if (!n) return null;
  return <div className={"nw-bar" + (n.urgent ? " urgent" : "")} role="status">
    <b>{t(n.urgent ? "Urgent" : "Please confirm that you have read this")}</b> <Link href={`/news/${n.id}`}>{tx(n.title)}</Link>
    {more.length > 0 && <Link href="/news" className="small">{t("and")} {more.length} {t("more")}</Link>}</div>;
}
