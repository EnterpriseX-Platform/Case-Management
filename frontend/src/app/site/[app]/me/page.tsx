"use client";
// The portal of a person: what waits for them, what runs, what is over, and
// how to ask for something new.
import { useEffect, useState } from "react";
import { CodeBox, Nothing, ServiceRows, SitePage } from "@/components/site/parts";
import { SignInForm } from "@/components/site/SignForms";
import Link from "@/components/TLink";
import { Err } from "@/components/ui";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { myCode, setMyCode } from "@/lib/public";
import { exampleRequests, mySite, sortRequests, type MySite, type SiteRequest, useSite, useVisitor } from "@/lib/site";
import { date, th } from "@lowcode/core/format";
import { currentLang } from "@/lib/i18n";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";

const stageOf = (r: SiteRequest) => (currentLang() === "en" && r.stageEn) || r.stage || th(r.status);
const Rows = ({ of, over }: { of: SiteRequest[]; over?: boolean }) => <ul className="st-rq">{of.map((r) => <li key={r.id}><Link href={`/me/${encodeURIComponent(r.id)}`}>
  <span><b>{tx(r.service) || tx(r.title)}</b><span>{r.number}{tx(r.title) && tx(r.title) !== tx(r.service) && <>, {tx(r.title)}</>}</span></span><span className={"st-st" + (over ? " over" : "")}>{over ? th(r.status) : stageOf(r)}</span><time dateTime={r.updatedAt}>{date(r.updatedAt)}</time></Link></li>)}</ul>;

export default function Me() {
  const { site, preview } = useSite(), v = useVisitor(), r = useRouter(), [e, setE] = useState<string>(), [add, setAdd] = useState(false), [busy, setBusy] = useState(false);
  const { data, error } = useLoad(async (): Promise<MySite | undefined> => (preview ? exampleRequests(site) : v ? mySite.all() : undefined), [v?.id, preview, site?.app]);
  const claim = (code: string) => { setBusy(true); setE(undefined); mySite.claim(code).then((x) => { setMyCode(""); r.push(x?.id ? `/me/${encodeURIComponent(x.id)}` : "/me"); }).catch((x) => setE(x.status === 404 ? t("No request has this code. Check it and try again.") : x.message)).finally(() => setBusy(false)); };
  // straight from a receipt, through the sign-in: the request just sent comes along
  useEffect(() => { if (!v || new URLSearchParams(location.search).get("add") !== "1") return; const c = myCode(); history.replaceState(null, "", location.pathname); if (c) claim(c); }, [v?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!site || (v === undefined && !preview)) return null;
  if (!v && !preview) return <SitePage title={t("My requests")} intro={t("Sign in to see what you sent and what waits for you.")} narrow><SignInForm onDone={() => {}} below={<p className="st-alt"><Link href="/login/reset">{t("Forgot your password?")}</Link></p>} />{site.signUp !== false && <p className="st-alt">{t("No account?")} <Link href="/signup">{t("Create one")}</Link></p>}</SitePage>;
  if (!data) return <SitePage title={t("My requests")}>{error && <><p className="st-quiet">{t("Your requests cannot be shown. If you work here, use the way in for officials.")}</p><Err e={error} /></>}</SitePage>;
  const { todo, running, over } = sortRequests(data.requests ?? []), none = !data.requests?.length, begun = (data.drafts ?? []).flatMap((d) => { const o = site.services.find((x) => x.process === d.process); return o ? [{ ...d, title: tx(o.title) }] : []; });
  const box = <div className="st-add"><h2>{t("Add a request by its code")}</h2><p>{t("One you sent before you had this account.")}</p><CodeBox onCode={claim} busy={busy} go="Add" /></div>;
  return <SitePage title={`${t("Hello")} ${data.name}`} intro={todo.length ? undefined : none ? t("This is where your requests stand once you sent one.") : t("Nothing waits for you now.")}
    actions={<><Link className="btn" href="/services">{t("New request")}</Link>{!none && <button type="button" className="btn-o" aria-expanded={add} onClick={() => setAdd(!add)}>{t("Add by code")}</button>}</>}>
    <Err e={e} />{add && box}
    {todo.length > 0 && <section className="st-todo"><h2>{todo.length === 1 ? t("One request waits for you") : `${todo.length} ${t("requests wait for you")}`}</h2><ul>{todo.map((x) => <li key={x.id}><div><b>{tx(x.service) || tx(x.title)}</b><span>{x.number}, {stageOf(x)}</span></div><Link className="btn" href={`/me/${encodeURIComponent(x.id)}`}>{t("Answer now")}</Link></li>)}</ul></section>}
    {begun.length > 0 && <section><h2>{t("Begun and not sent")}</h2><ul className="st-rq">{begun.map((d) => <li key={d.process}><Link href={`/s/${encodeURIComponent(d.process)}`}><span><b>{d.title}</b></span><span className="st-st">{t("Go on filling in")}</span><time dateTime={d.at}>{date(d.at)}</time></Link></li>)}</ul></section>}
    {running.length > 0 && <section><h2>{t("The office is working on these")}</h2><Rows of={running} /></section>}
    {over.length > 0 && <section><h2>{t("Finished")}</h2><Rows of={over} over /></section>}
    {none && (site.services.length ? <section><h2>{t("What you can ask for")}</h2><ServiceRows services={site.services.slice(0, 6)} /></section> : <Nothing title={t("No online service is open yet")} />)}
    {none && box}
  </SitePage>;
}
