"use client";
// The blocks of a page made of sections. Each draws itself on whatever ground
// its section has; blocks.css holds the shapes, the look gives the colours.
import { useState } from "react";
import type { Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { openPublicFile, setMyCode } from "@/lib/public";
import { date } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { fileSize, openFile } from "@lowcode/forms/Files";
import UiIcon from "@lowcode/ui/Icon";
import { leadsTo, useAround, type Around, type Service } from "./around";
import { iconFor } from "./icons";
import Motif from "./Motif";
import { Buttons, findServices, Go, Lead, Photo, serviceMeta, ServiceIcon, ServiceSearch } from "./parts";
import Words, { Rich, say, useEdit, type Item } from "./Words";

type B = { w: Widget };
export { findServices };

/** The beginning of a page. split: words beside a drawing or picture; search: a search in the middle; picture: words on the ground of the section. */
export function Hero({ w }: B) {
  const { services } = useAround(), e = useEdit(), look = w.look ?? "split", first = (services ?? []).slice(0, 4);
  const words = <div className="he-w"><h1><Words of={w} k="title" ph="What this place is for, in a few words" /></h1>
    {(e || say(w, "text")) && <p className="he-t"><Words of={w} k="text" ph="Who it is for and what one can do here" /></p>}
    {(look === "search" || w.search) && <ServiceSearch />}
    {look === "search" && first.length > 1 && <nav className="he-n" aria-label={t("Services")}>{first.map((s) => <Go key={s.key} url={s.href}>{s.title}</Go>)}</nav>}
    <Buttons w={w} /></div>;
  if (look === "search") return <div className="he he-search">{words}<div className="he-a"><Motif name={w.motif} band /></div></div>;
  if (look === "picture") return <div className="he he-picture">{words}</div>;
  return <div className="he he-split">{words}<div className="he-p">{w.image ? <Photo file={w.image} alt={w.alt} /> : <Motif name={w.motif} />}</div></div>;
}

/** The services as the builder ordered them: hidden ones left out, new ones at the end. */
export function ordered(all: Service[], items: Item[] = []): (Service & { icon: string })[] {
  const by = new Map(all.map((s) => [s.key, s])), named = items.filter((x) => x.ref && by.has(x.ref)), told = new Set(named.map((x) => x.ref));
  return [...named.filter((x) => !x.hide).map((x) => ({ ...by.get(x.ref!)!, icon: x.icon || iconFor(by.get(x.ref!)!.title) })), ...all.filter((s) => !told.has(s.key)).map((s) => ({ ...s, icon: iconFor(s.title) }))];
}
/** Whether a block would be an empty place on the page: then it is left out, and its section with it when it was alone. */
export function nothing(w: Widget, a: Around): boolean {
  const items = w.items ?? [];
  switch (w.widget) {
    case "news": return !!a.news && !a.news.length;
    case "services": return !!a.services && !a.outside && !a.services.length;
    case "files": return !items.some((x) => x.file);
    case "logos": return !items.some((x) => x.image || say(x, "title"));
    case "links": return !items.some((x) => x.url && say(x, "title"));
    case "faq": case "steps": return !items.some((x) => say(x, "title"));
    case "figures": return !w.values?.some((n) => !!n); // a new service has nothing to show yet: a row of noughts tells nobody anything
    case "image": return !w.image && !w.motif;
    case "banner": return !!w.round && !!a.rounds && !a.rounds[w.round]?.open.length;
    case "contact": { const c = a.contact; return !items.length && !(c && (tx(c.address) || c.phone || c.email || tx(c.hours))); }
    default: return false;
  }
}
export function Services({ w }: B) {
  const { services, outside } = useAround(), e = useEdit();
  if (!services) return null;
  const all = ordered(services, w.items), most = w.count || 0, shown = most ? all.slice(0, most) : all, list = w.look === "list";
  if (!all.length && !e && !outside) return null;
  return <div><Lead w={w} ph="Services" />
    {all.length ? <ul className={list ? "sv-l" : "sv-t"}>{shown.map((s) => <li key={s.key}><Go url={s.href} className="sv"><ServiceIcon name={s.icon} size={list ? 32 : 44} /><span className="sv-b"><b>{s.title}</b>{s.about && <span className="sv-a">{s.about}</span>}</span>{serviceMeta(s)}</Go></li>)}</ul>
      : <p className="pb-none">{t(e ? "The services of the app appear here once there are any." : "No online service is open yet")}</p>}
    {shown.length < all.length && <p className="pb-more"><Go url={leadsTo({ to: "services" }, outside)}>{t("See all services")} ({all.length})</Go></p>}</div>;
}

const FIGURE = { received: "Requests received", finished: "Requests finished", days: "Usual time needed" } as const;
/** Live figures; the server fills them in, and leaves out what would tell about single cases. */
export function Figures({ w }: B) {
  const e = useEdit(), { services } = useAround();
  const all = (w.items ?? []).map((x, i) => ({ x, i, n: w.values?.[i], kind: x.count ?? "received" as const })).filter((f) => e || typeof f.n === "number");
  if (!all.length) return e ? <div><Lead w={w} /><p className="pb-none">{t("Choose at the side which figures are shown here.")}</p></div> : null;
  return <div><Lead w={w} /><dl className="fg">{all.map(({ x, i, n, kind }) => <div key={i}>
    <dt><Words of={x} k="title" at={{ list: "items", i }} ph={FIGURE[kind]} usual={t(FIGURE[kind])} />{(e || say(x, "text")) && <span><Words of={x} k="text" at={{ list: "items", i }} ph="In short (may stay empty)" usual={services?.find((s) => s.key === x.ref)?.title} /></span>}</dt>
    <dd>{typeof n === "number" ? (Math.round(n * 10) / 10).toLocaleString("en-US") : <span className="fg-0" title={t("Counted once the page is open to everybody")}>…</span>}{kind === "days" && <small> {t("working days")}</small>}</dd></div>)}</dl></div>;
}

export function StepsRow({ w }: B) {
  const e = useEdit(), items = w.items ?? [];
  return <div><Lead w={w} ph="How it works" /><ol className={"stx stx-" + Math.min(items.length, 5)}>{items.map((x, i) => <li key={i}><i aria-hidden>{i + 1}</i><div><b><Words of={x} k="title" at={{ list: "items", i }} ph="Step" /></b>{(e || say(x, "text")) && <p><Words of={x} k="text" at={{ list: "items", i }} ph="In short (may stay empty)" /></p>}
    {x.url && !e && <Go url={x.url} className="pb-a">{t("Open")}</Go>}</div></li>)}</ol><Buttons w={w} /></div>;
}

export function NewsRow({ w }: B) {
  const { news, outside } = useAround(), e = useEdit(), most = w.count || 4, shown = (news ?? []).slice(0, most), [first, ...rest] = shown;
  if (!first) return e ? <div><Lead w={w} ph="News" /><p className="pb-none">{t("News appears here once there is some. Without any this part is not shown.")}</p></div> : null;
  return <div><div className="pb-lm"><Lead w={say(w, "title") || e ? w : { ...w, title: "ข่าวประชาสัมพันธ์", titleEn: "News" }} ph="News" />{(news!.length > most || outside) && <Go url="/news" className="pb-a">{t("All news")}</Go>}</div>
    <div className={"nr" + (rest.length ? "" : " one")}><Go url={`/news/${first.id}`} className="nr-1">{first.image && <Photo file={first.image} alt={first.imageAlt} />}<time>{date(first.at)}</time><b>{tx(first.title)}</b>{tx(first.summary) && <p>{tx(first.summary)}</p>}</Go>
      {rest.length > 0 && <ul>{rest.map((n) => <li key={n.id}><Go url={`/news/${n.id}`}><time>{date(n.at)}</time><b>{tx(n.title)}</b></Go></li>)}</ul>}</div></div>;
}

export function Questions({ w }: B) {
  const e = useEdit();
  return <div className="qa"><Lead w={w} ph="Questions people ask" /><div>{(w.items ?? []).map((x, i) => (e
    ? <div key={i} className="qa-e"><b><Words of={x} k="title" at={{ list: "items", i }} ph="Question" /></b><Rich of={x} at={{ list: "items", i }} ph="Answer" rows={4} /></div>
    : say(x, "title") && <details key={i}><summary>{say(x, "title")}</summary><Rich of={x} ph="" /></details>))}</div></div>;
}

/** Words beside a picture or drawing; look: the side the picture is on. */
export const Beside = ({ w }: B) => <div className={"by" + (w.look === "left" ? " by-l" : "")}><div className="by-w">{<BesideTitle w={w} />}<Rich of={w} ph="Write here what people should know" /><Buttons w={w} /></div>
  <div className="by-p">{w.image ? <Photo file={w.image} alt={w.alt} /> : <Motif name={w.motif ?? "people"} at="xMidYMid" />}</div></div>;
const BesideTitle = ({ w }: B) => (useEdit() || say(w, "title") ? <h2><Words of={w} k="title" ph="Heading" /></h2> : null);

/** People or offices to turn to; without any: what the site says of itself. */
export function Contacts({ w }: B) {
  const { contact: c } = useAround(), e = useEdit(), items = w.items ?? [];
  const lines = (x: { phone?: string; email?: string; url?: string }) => <>{x.phone && <span><UiIcon name="phone" /><Go url={`tel:${x.phone.replace(/[^\d+#*]/g, "")}`}>{x.phone}</Go></span>}{x.email && <span><UiIcon name="mail" /><Go url={`mailto:${x.email}`}>{x.email}</Go></span>}
    {x.url && (/^(tel|mailto):/.test(x.url) ? <span><UiIcon name={x.url.startsWith("tel") ? "phone" : "mail"} /><Go url={x.url}>{x.url.replace(/^\w+:/, "")}</Go></span> : <span><UiIcon name="map" /><Go url={x.url}>{t("Open the map or page")}</Go></span>)}</>;
  const own = !items.length && c && (tx(c.address) || c.phone || c.email || tx(c.hours));
  if (!items.length && !own && !e) return null;
  return <div><Lead w={w} ph="Contact us" />
    {own ? <div className="ct">{(c!.phone || c!.email) && <div className="ct-1"><b>{t("Call or write")}</b>{lines({ phone: c!.phone, email: c!.email })}</div>}{tx(c!.hours) && <div className="ct-1"><b>{t("Opening hours")}</b><p>{tx(c!.hours)}</p></div>}{tx(c!.address) && <div className="ct-1"><b>{t("Where we are")}</b><p>{tx(c!.address)}</p></div>}</div>
      : items.length ? <ul className="ct">{items.map((x, i) => <li key={i} className="ct-1">{x.image && <Photo file={x.image} className="ct-p" />}<b><Words of={x} k="title" at={{ list: "items", i }} ph="Person or office" /></b>{(e || say(x, "text")) && <p><Words of={x} k="text" at={{ list: "items", i }} ph="What they help with, place, opening hours" /></p>}{lines(x)}</li>)}</ul>
        : <p className="pb-none">{t("Shows the contact of the site, or the people and offices added at the side.")}</p>}</div>;
}

export function Logos({ w }: B) {
  const e = useEdit(), items = (w.items ?? []).map((x, i) => ({ x, i })).filter(({ x }) => e || x.image || say(x, "title"));
  return <div><Lead w={w} ph="Together with" />{items.length ? <ul className="lg">{items.map(({ x, i }) => <li key={i}><Go url={x.url}>{x.image ? <Photo file={x.image} alt={say(x, "title")} /> : <span><Words of={x} k="title" at={{ list: "items", i }} ph="Name" /></span>}</Go></li>)}</ul> : e && <p className="pb-none">{t("Add logos at the side.")}</p>}</div>;
}

const ending = (name: string) => (/\.(\w{1,5})$/.exec(name)?.[1] ?? "").toUpperCase();
export function FileList({ w }: B) {
  const { outside } = useAround(), e = useEdit(), [bad, setBad] = useState(false), items = (w.items ?? []).map((x, i) => ({ x, i })).filter(({ x }) => e || x.file);
  return <div><Lead w={w} ph="Documents and forms" />{bad && <p className="err" role="alert">{t("The file cannot be opened now. Try again in a moment.")}</p>}
    {items.length ? <ul className="fl">{items.map(({ x, i }) => <li key={i}><span className="fl-k" aria-hidden>{x.file ? ending(x.file.name) || "–" : "?"}</span><span className="fl-n"><b><Words of={x} k="title" at={{ list: "items", i }} ph="Name of the document" usual={x.file?.name} /></b>{(e || say(x, "text")) && <span><Words of={x} k="text" at={{ list: "items", i }} ph="In short (may stay empty)" /></span>}</span>
      {x.file ? <button type="button" className="btn-o" disabled={!!e} onClick={() => { setBad(false); (outside ? openPublicFile : openFile)(x.file!).catch(() => setBad(true)); }} aria-label={`${t("Download")} ${say(x, "title") || x.file.name}`}>{t("Download")}{x.file.size ? <small>{fileSize(x.file.size)}</small> : null}</button> : <span className="muted">{t("No file chosen yet")}</span>}</li>)}</ul>
      : e && <p className="pb-none">{t("Add files at the side.")}</p>}</div>;
}

/** The way back to a request with the code one got. The code never stands in an address. */
export function CodeBox({ w }: B) {
  const { track } = useAround(), e = useEdit(), r = useRouter(), [code, setCode] = useState("");
  return <div className="cb"><header className="pb-l"><h2><Words of={w} k="title" ph="Follow my request" usual={t("Follow my request")} /></h2><p><Words of={w} k="text" ph="Type the code you got when you sent it" usual={t("Type the code you got when you sent it")} /></p></header>
    <form inert={!!e} onSubmit={(x) => { x.preventDefault(); const c = code.trim(); if (c && track) { setMyCode(c); r.push(track); } }}>
      <input className="mono" aria-label={t("Code you got when you sent it")} autoComplete="off" autoCapitalize="characters" spellCheck={false} placeholder="XXXX-XXXX-XXXX" value={code} onChange={(x) => setCode(x.target.value.toUpperCase())} /><button className="btn">{t("Open")}</button></form></div>;
}

/** Big words with one thing to do. */
export const Call = ({ w }: B) => <div className="cta"><Lead w={w} ph="What people should do now" /><Buttons w={w} /></div>;

export const BigHeading = ({ w }: B) => <Lead w={w} />;
export const TextBlock = ({ w }: B) => <div className="tb"><Rich of={w} ph="Write here what people should know" rows={8} /></div>;
export function PictureWide({ w }: B) {
  const e = useEdit();
  if (!w.image && !w.motif) return e ? <p className="pb-none">{t("Choose a picture or a drawing at the side.")}</p> : null;
  return <figure className="pw">{w.image ? <Photo file={w.image} alt={w.alt} /> : <Motif name={w.motif} at="xMidYMid" />}{(e || say(w, "text")) && <figcaption><Words of={w} k="text" ph="Text under the picture" /></figcaption>}</figure>;
}
export function LinkList({ w }: B) {
  const e = useEdit(), items = (w.items ?? []).map((x, i) => ({ x, i })).filter(({ x }) => e || (x.url && say(x, "title")));
  return <div><Lead w={w} /><ul className="sv-l">{items.map(({ x, i }) => <li key={i}><Go url={x.url} className={"sv" + (e && !x.url ? " nowhere" : "")}>{x.icon && <ServiceIcon name={x.icon} />}<span className="sv-b"><b><Words of={x} k="title" at={{ list: "items", i }} ph="Name" /></b>{(e || say(x, "text")) && <span className="sv-a"><Words of={x} k="text" at={{ list: "items", i }} ph="In short (may stay empty)" /></span>}</span></Go></li>)}</ul></div>;
}
