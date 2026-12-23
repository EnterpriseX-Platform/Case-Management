"use client";
// The first page of a site nobody made a page for: from its name, its
// services, its news and its contact, in the order a visitor asks for them.
import Motif from "@/components/blocks/Motif";
import Link from "@/components/TLink";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { type Site, useVisitor } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import Picture from "@lowcode/ui/Picture";
import { CodeBox, firstLines, Nothing, ServiceRows, useTitle } from "./parts";

const FEW = 6;

export function NewsLead({ news }: { news: Site["news"] }) {
  const [a, ...rest] = news;
  if (!a) return null;
  const to = (id: string) => `/news/${encodeURIComponent(id)}`;
  return <div className={"st-news" + (rest.length ? "" : " one")}>
    <Link className="st-news-a" href={to(a.id)}>{a.image && <Picture file={a.image} alt={a.imageAlt} />}<time dateTime={a.at}>{date(a.at)}</time><b>{tx(a.title)}</b>{tx(a.summary) && <span>{firstLines(tx(a.summary))}</span>}</Link>
    {rest.length > 0 && <ul>{rest.map((n) => <li key={n.id}><Link href={to(n.id)}><time dateTime={n.at}>{date(n.at)}</time><b>{tx(n.title)}</b></Link></li>)}</ul>}</div>;
}

export default function SiteHome({ site }: { site: Site }) {
  useTitle();
  const v = useVisitor(), all = site.services, one = all.length === 1 ? all[0] : undefined, asks = site.accounts !== "none", c = site.contact ?? {};
  const steps: [string, string][] = [
    ["Choose a service", "Read what it needs and how long it takes before you begin."],
    ["Fill in the request", "What you typed is kept while you fill it in, and you see all of it before you send it."],
    ["Get a number and a code", site.accounts === "needed" ? "The request stands in your account at once." : "The code opens your request again from any device."],
    ["Follow it to the end", "See which stage it is at, answer when the office asks, and take your documents here."],
  ];
  return <>
    <section className="st-hero"><div className="st-wrap"><div className="st-hero-t">
      <h1>{tx(site.title)}</h1>{tx(site.tagline) && <p>{tx(site.tagline)}</p>}
      {all.length > 0 && <div className="st-acts">{one ? <Link className="btn st-big" href={`/s/${encodeURIComponent(one.process)}`}>{t("Start a request")}</Link> : <a className="btn st-big" href="#services">{t("Choose a service")}</a>}
        {v && asks ? <Link className="btn-o st-big" href="/me">{t("My requests")}</Link> : <Link className="btn-o st-big" href="/track">{t("Follow my request")}</Link>}</div>}
    </div><div className="st-hero-p" aria-hidden><Motif name="papers" /></div></div></section>

    <section className="st-sec" id="services"><div className="st-wrap">
      {all.length ? <><div className="st-sh"><h2>{t(one ? "What you can do here" : "Online services")}</h2>{all.length > FEW && <Link href="/services">{t("All services")} ({all.length})</Link>}</div><ServiceRows services={all.slice(0, FEW)} /></>
        : <Nothing title={t("No online service is open yet")}><p>{t("When one opens, it stands here.")}</p></Nothing>}
    </div></section>

    {all.length > 0 && <section className="st-sec st-tint"><div className="st-wrap"><h2>{t("How it works")}</h2>
      <ol className="st-steps">{steps.map(([a, b], i) => <li key={a}><i aria-hidden>{i + 1}</i><b>{t(a)}</b><span>{t(b)}</span></li>)}</ol></div></section>}

    {all.length > 0 && <section className="st-sec st-deep"><div className="st-wrap st-band"><div><h2>{t("Sent a request already?")}</h2><p>{t("Type the code of your receipt to see where it stands.")}</p></div><CodeBox /></div></section>}

    {site.news.length > 0 && <section className="st-sec"><div className="st-wrap"><div className="st-sh"><h2>{t("News")}</h2><Link href="/news">{t("All news")}</Link></div><NewsLead news={site.news.slice(0, 5)} /></div></section>}

    {(tx(c.address) || c.phone || c.email) && <section className="st-sec st-line"><div className="st-wrap st-ct"><h2>{t("Contact")}</h2>
      <dl>{c.phone && <div><dt>{t("Phone")}</dt><dd><a className="st-tel" href={`tel:${c.phone.replace(/[^\d+*#]/g, "")}`}>{c.phone}</a></dd></div>}{c.email && <div><dt>{t("E-mail")}</dt><dd><a href={`mailto:${c.email}`}>{c.email}</a></dd></div>}
        {tx(c.address) && <div><dt>{t("Address")}</dt><dd className="pre">{tx(c.address)}</dd></div>}{tx(c.hours) && <div><dt>{t("Opening hours")}</dt><dd className="pre">{tx(c.hours)}</dd></div>}</dl></div></section>}
  </>;
}
