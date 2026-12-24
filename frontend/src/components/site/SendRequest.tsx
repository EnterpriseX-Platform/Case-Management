"use client";
// Sending a request in four steps: what it needs, the form, a look at all of
// it, the receipt. The form is the one everybody fills in (TaskForm).
import { useEffect, useMemo, useRef, useState } from "react";
import { NoticeText } from "@/components/Notice";
import RoundLine from "@/components/RoundLine";
import TaskForm from "@/components/TaskForm";
import Link from "@/components/TLink";
import { Err } from "@/components/ui";
import { api, Form, Work } from "@/lib/api";
import { keyOf } from "@/lib/href";
import { t } from "@/lib/i18n";
import { keep, kept, PublicForm, Receipt, sendFile, setMyCode, usePublicHome } from "@/lib/public";
import { mySite, offerOf, toBring, useSite, useVisitor, type Site } from "@/lib/site";
import { date, dt } from "@lowcode/core/format";
import { Outside, type OutsideForm } from "@lowcode/core/outside";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { said } from "@lowcode/core/said";
import { activePages } from "@lowcode/forms/FormRenderer";
import ReadOnlyForm, { partsOf } from "@lowcode/forms/ReadOnlyForm";
import RichText from "@lowcode/ui/RichText";
import { Gone, ServiceIcon, SitePage, useTitle } from "./parts";
import { SignInForm } from "./SignForms";

type Old = { data: Record<string, unknown>; ticket?: string; at: number };
type Look = { data: Record<string, unknown>; yes: () => void; no: (e: Error) => void };
const STEPS = ["What you need", "Fill in", "Look it over", "Sent"];

/** How far one is. */
const Progress = ({ at }: { at: number }) => <ol className="st-prog" aria-label={t("Steps")}>{STEPS.map((s, i) => <li key={s} className={i < at ? "done" : i === at ? "on" : ""} aria-current={i === at ? "step" : undefined}><i aria-hidden /><span>{t(s)}</span></li>)}</ol>;

export default function SendRequest({ process }: { process: string }) {
  const { site, preview } = useSite(), v = useVisitor(), offer = offerOf(site?.services, keyOf("process", process)), app = site?.app ?? "";
  const path = `/api/public/services/${encodeURIComponent(app)}/${encodeURIComponent(offer?.process ?? process)}`, me = v?.id, asks = !!site && site.accounts !== "none";
  const { data, error } = useLoad(async () => {
    if (!app || v === undefined) return undefined;
    const f = await api.get<PublicForm>(path).catch((x) => { throw new Error(x.status === 404 ? "404" : x.message); });
    // kept under the name of the service, not under what the address says for it
    const tab = kept({ app, process: f.process }), mine = me && asks ? await mySite.draft(f.process).catch(() => null) : null;
    // begun on another device, or in this tab before the sign-in: the later one counts
    const old: Old | undefined = mine && (!tab || Date.parse(mine.at) > tab.at) ? { data: mine.data, ticket: mine.ticket, at: Date.parse(mine.at) } : tab ? { data: tab.data, ticket: tab.form.ticket, at: tab.at } : undefined;
    return { f, old };
  }, [path, app, me, v === undefined]);
  if (!site) return null;
  if (error === "404" && !preview) return <Gone title="This service is not open">{t("It may have been closed, or it has another name now.")}</Gone>;
  const title = tx(data?.f.title ?? offer?.title);
  if (!data) return <SitePage title={title || t("Online services")} back={{ href: "/services", label: t("All services") }}>{error === "404" ? <p className="st-quiet">{t("The form can be seen here once the app is published.")}</p> : <Err e={error} />}</SitePage>;
  return <Sending key={`${data.f.process}/${me ?? ""}`} site={site} f={data.f} old={data.old} me={asks ? me : undefined} path={path} title={title} />;
}

function Sending({ site, f, old, me, path, title }: { site: Site; f: PublicForm; old?: Old; me?: string; path: string; title: string }) {
  const [at, setAt] = useState(old && !(site.accounts === "needed" && !me) ? 1 : 0), [look, setLook] = useState<Look>(), [done, setDone] = useState<Receipt>(), [read, setRead] = useState(false);
  const of = { app: site.app, process: f.process }, ticket = old?.ticket || f.ticket, since = useRef(old?.at ?? Date.now()), chain = useRef<Promise<unknown>>(Promise.resolve());
  useTitle(title);
  const go = (n: number) => { setAt(n); window.scrollTo(0, 0); };
  const ctx = useMemo<OutsideForm>(() => ({
    purposes: f.purposes, limits: f.limits, stays: !!me, submit: "Look it over",
    upload: (x) => sendFile(`${path}/files`, x, { "X-Ticket": ticket }),
    draft: (data) => { keep(of, ticket, data, since.current); if (me) chain.current = chain.current.then(() => mySite.keep(f.process, { data, ticket })).catch(() => {}); },
    // the form is right: it is shown once more, and goes when the person says so
    send: (data) => new Promise<void>((yes, no) => { setLook({ data, yes, no }); go(2); }),
  }), [f, path, me]); // eslint-disable-line react-hooks/exhaustive-deps
  if (done) return <Sent r={done} title={title} site={site} me={me} />;
  const pages = f.schema?.pages?.length ? f.schema.pages : [{ key: "", title }], all = look?.data ?? {}, first = f.schema?.pages?.[0]?.key ?? "";
  const back = at === 0 ? { href: "/services", label: t("All services") } : undefined;
  return <div className="st-wrap st-page">
    {back && <nav className="st-back" aria-label={t("Back")}><Link href={back.href}>{back.label}</Link></nav>}
    <header className="st-ph st-svh"><ServiceIcon title={title} size={56} /><h1>{title}</h1></header>
    {!f.schema ? <div className="st-two"><div><div className="st-now stop"><div><b>{t("This service does not take requests now")}</b><span><RoundLine s={f.round} full /></span></div></div>{tx(f.intro) && <RichText text={tx(f.intro)} />}</div></div> : <>
      <Progress at={at} />
      {at === 0 && <Before f={f} site={site} me={me} onStart={() => go(1)} onRead={() => setRead(true)} />}
      <div hidden={at !== 1}>{at > 0 && <div className="st-fill">
        {old && at === 1 && <p className="st-quiet">{t("You go on where you stopped on")} {dt(new Date(old.at).toISOString())}</p>}
        <Outside.Provider value={ctx}><TaskForm work={{ id: "new", name: title, assignee: "", status: "open", draft: old?.data, draftAt: old ? new Date(old.at).toISOString() : undefined } as unknown as Work} form={{ key: "public", name: title, schema: f.schema } as Form} rules={f.rules} me="" onDone={() => {}} /></Outside.Provider></div>}</div>
      {at === 2 && look && <Overview parts={partsOf(activePages(pages, all), f.schema.fields, all, first)} data={all} onBack={() => { look.no(new Error("")); setLook(undefined); go(1); }}
        onSend={() => api.post<Receipt>(path, { ticket, notice: f.notice?.sum ?? "", data: look.data }).then((r) => { look.yes(); keep(of, "", null, 0); if (me) void chain.current.then(() => mySite.forget(f.process)); setMyCode(r.code); setDone(r); window.scrollTo(0, 0); })} />}
    </>}
    {read && f.notice && <NoticeText n={f.notice} onClose={() => setRead(false)} />}
  </div>;
}

/** Before one begins: what it is, what to have ready, how long it takes. */
function Before({ f, site, me, onStart, onRead }: { f: PublicForm; site: Site; me?: string; onStart: () => void; onRead: () => void }) {
  const bring = toBring(f.schema), parts = f.schema?.pages?.length ?? 0, must = site.accounts === "needed" && !me, [sign, setSign] = useState(false);
  const next = typeof location === "undefined" ? "" : `?next=${encodeURIComponent(`/s/${encodeURIComponent(f.process)}`)}`;
  return <div className="st-two"><div>
    {tx(f.intro) && <section><RichText text={tx(f.intro)} /></section>}
    <section><h2>{t("Have this ready")}</h2>{bring.length ? <ul className="st-bring">{bring.map((b) => <li key={b.label}><b>{b.label}</b>{!b.need && <span>{t("if you have it")}</span>}</li>)}</ul> : <p>{t("No documents are asked for. The form is all it needs.")}</p>}</section>
  </div><aside className="st-side">
    <section><dl className="st-dl">{!!f.days && <><dt>{t("Time to an answer")}</dt><dd><b>{f.days} {t("working days")}</b></dd></>}{f.round && <><dt>{t("Open")}</dt><dd><RoundLine s={f.round} /></dd></>}{parts > 1 && <><dt>{t("Parts of the form")}</dt><dd>{parts}</dd></>}</dl>
      {must ? <><h2>{t("Sign in to begin")}</h2><p>{t("This service keeps your request in your account, so that you find it again.")}</p>
        {sign ? <SignInForm onDone={onStart} /> : <div className="st-acts col"><button type="button" className="btn st-wide" onClick={() => setSign(true)}>{t("Sign in")}</button>{site.signUp !== false && <Link className="btn-o st-wide" href={`/signup${next}`}>{t("Create an account")}</Link>}</div>}</>
        : <><button type="button" className="btn st-wide st-big" onClick={onStart}>{t("Begin")}</button>
          {site.accounts === "offered" && !me && <p className="st-alt">{t("It works without an account.")} <Link href={`/login${next}`}>{t("Sign in")}</Link> {t("to go on with it on another device.")}</p>}</>}
      {f.notice && <p className="st-alt">{t("What you write here is used only for this request.")} <button type="button" className="link" onClick={onRead}>{t("Read the privacy notice")}</button></p>}</section></aside></div>;
}

/** All of it once more, before it goes. */
function Overview({ parts, data, onBack, onSend }: { parts: ReturnType<typeof partsOf>; data: Record<string, unknown>; onBack: () => void; onSend: () => Promise<unknown> }) {
  const [busy, setBusy] = useState(false), [e, setE] = useState<string>(), h = useRef<HTMLHeadingElement>(null);
  useEffect(() => h.current?.focus({ preventScroll: true }), []);
  return <div className="st-over"><h2 ref={h} tabIndex={-1}>{t("Is everything right?")}</h2><p>{t("This is what the office gets. After sending you can only change it when the office asks.")}</p>
    <ReadOnlyForm parts={parts} data={data} /><Err e={e} />
    <div className="st-acts st-end"><button type="button" className="btn-o st-big" disabled={busy} onClick={onBack}>{t("Change something")}</button><button type="button" className="btn st-big" disabled={busy} onClick={() => { setBusy(true); setE(undefined); onSend().catch((x) => { setE(said(x)); setBusy(false); }); }}>{t(busy ? "Sending…" : "Send the request")}</button></div></div>;
}

/** The receipt: the number, the code, and what happens now. */
function Sent({ r, title, site, me }: { r: Receipt; title: string; site: Site; me?: string }) {
  const [copied, setCopied] = useState(false), { data: org } = usePublicHome();
  return <div className="st-wrap st-page st-narrow"><Progress at={4} />
    <header className="st-ph"><div><h1>{t("We received your request")}</h1><p className="st-lead">{title}</p></div></header>
    <section className="st-rc"><dl><div><dt>{t("Case no.")}</dt><dd>{r.number}</dd></div><div><dt>{t("Received")}</dt><dd>{dt(r.at)}</dd></div>{r.from !== r.at && <div><dt>{t("Counts from")}</dt><dd>{dt(r.from)}</dd></div>}{r.due && <div><dt>{t("Answer by")}</dt><dd>{date(r.due)}</dd></div>}<div className="st-only"><dt>{t("Office")}</dt><dd>{org?.org || tx(site.title)}</dd></div></dl>
      {r.code && <div className="st-rc-c"><span>{t("Your code")}</span><b className="mono">{r.code}</b><div className="st-acts st-noprint"><button type="button" className="btn-o" onClick={() => navigator.clipboard?.writeText(r.code).then(() => setCopied(true)).catch(() => {})}>{t(copied ? "Copied" : "Copy")}</button><button type="button" className="btn-o" onClick={() => window.print()}>{t("Print")}</button></div>
        <p>{t("Whoever has this code can see the request, so keep it to yourself.")}{r.mailed && <> {t("We also sent it to your e-mail address.")}</>}</p></div>}</section>
    <section><h2>{t("What happens now")}</h2><ol className="st-next"><li>{t("The office reads your request")}{r.due && <> {t("and answers by")} {date(r.due)}</>}</li><li>{t("If something is missing, you are asked for it on the page of your request")}</li><li>{t("The answer and your documents stand there as well")}</li></ol></section>
    <div className="st-acts st-noprint">{me ? <Link className="btn st-big" href="/me">{t("See it in my account")}</Link> : <Link className="btn st-big" href="/track">{t("Follow my request")}</Link>}
      {!me && site.accounts !== "none" && <Link className="btn-o st-big" href={`/login?next=${encodeURIComponent("/me?add=1")}`}>{t("Keep it in an account")}</Link>}</div></div>;
}
