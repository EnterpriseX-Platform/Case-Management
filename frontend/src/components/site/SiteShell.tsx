"use client";
// The frame of the site of an app: its own name, look, menu and foot, and
// nothing of the system behind it. Everything it needs a visitor may know.
import { Suspense, useEffect, useMemo, useRef, useState } from "react";
import ById from "@/components/ById";
import { currentLang, setLang, t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { usePagePath } from "@/lib/nav";
import { sessionBack, sessionEnded, SESSION_ENDED } from "@/lib/api";
import { forgetEnded, leaveSite, siteMenu, siteMenuAt, siteMenuHref, useSite, useVisitor, type Site, type SiteMenu, type Visitor } from "@/lib/site";
import { siteNow, withTenant } from "@/lib/tenant";
import { Outside, type OutsideForm } from "@lowcode/core/outside";
import { tx } from "@lowcode/core/text";
import { useWaiting } from "@lowcode/core/waiting";
import { applyOwn, useTheme } from "@lowcode/look/theme";
import Icon from "@lowcode/ui/Icon";
import Modal from "@lowcode/ui/Modal";
import { linkable } from "@lowcode/ui/markup";
import { SignInForm } from "./SignForms";

/** Pictures and files on the pages are those for everyone. */
const EVERYONE: OutsideForm = { purposes: [], limits: { maxBytes: 0, types: [], storage: "" }, upload: () => Promise.reject(new Error("closed")), draft: () => {}, send: () => Promise.reject(new Error("closed")) };
const SHOWN = 6; // entries beside each other; the rest under "More"

const initials = (name: string) => Array.from(name.replace(/@.*/, "").trim()).find((c) => /[\p{L}\p{N}]/u.test(c) && !/[เแโใไ]/.test(c))?.toUpperCase() ?? "?";

/** An entry of the menu: a page of the site, or another address. */
function Entry({ m, on, onClick }: { m: SiteMenu; on: boolean; onClick?: () => void }) {
  const href = siteMenuHref(m), a = { className: on ? "on" : "", "aria-current": on ? ("page" as const) : undefined, onClick };
  if (m.kind === "link" && !linkable(href)) return null;
  return m.kind === "link" && !href.startsWith("/") ? <a href={href} target="_blank" rel="noopener noreferrer" {...a}>{tx(m.label)}</a> : <Link href={href} {...a}>{tx(m.label)}</Link>;
}

function Who({ v }: { v: Visitor }) {
  const [open, setOpen] = useState(false), box = useRef<HTMLDivElement>(null), path = usePagePath();
  useEffect(() => setOpen(false), [path]);
  useEffect(() => {
    if (!open) return;
    const m = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false); }, k = (e: KeyboardEvent) => { if (e.key === "Escape") setOpen(false); };
    document.addEventListener("mousedown", m); document.addEventListener("keydown", k);
    return () => { document.removeEventListener("mousedown", m); document.removeEventListener("keydown", k); };
  }, [open]);
  return <div className="st-who" ref={box}>
    <button type="button" aria-expanded={open} aria-label={`${t("My account")}: ${v.name}`} onClick={() => setOpen(!open)}><i aria-hidden>{initials(v.name)}</i><span>{v.name}</span></button>
    {open && <div className="st-pop"><Link href="/me">{t("My requests")}</Link><Link href="/me/profile">{t("My account")}</Link><button type="button" onClick={() => leaveSite().then(() => location.assign(home()))}>{t("Sign out")}</button></div>}
  </div>;
}
const home = () => { const at = siteNow(); return at && !at.own ? withTenant(`/site/${encodeURIComponent(at.app)}`) : "/"; };

function Header({ site, menu, at }: { site: Site; menu: SiteMenu[]; at: number }) {
  const theme = useTheme(), who = useVisitor(), v = useSite().preview ? null : who, [sheet, setSheet] = useState(false), path = usePagePath();
  const org = site.org || theme.org, logo = site.theme?.logo || theme.logo, other = currentLang() === "th" ? "en" : "th", asks = site.accounts !== "none", preview = useSite().preview;
  useEffect(() => setSheet(false), [path]);
  useEffect(() => { if (!preview) forgetEnded(); }, [preview]);
  const more = menu.slice(SHOWN);
  return <header className="st-hd"><div className="st-wrap">
    <Link href="/" className="st-brand">{logo ? <img src={logo} alt="" /> : <i aria-hidden>{initials(tx(site.title))}</i>}<span><b>{tx(site.title)}</b>{org && org !== tx(site.title) && <small>{org}</small>}</span></Link>
    <nav className="st-nav" aria-label={t("Menu")}>{menu.slice(0, SHOWN).map((m, i) => <Entry key={i} m={m} on={i === at} />)}
      {more.length > 0 && <details className="st-more" key={path}><summary className={at >= SHOWN ? "on" : ""}>{t("More")}</summary><div className="st-pop">{more.map((m, i) => <Entry key={i} m={m} on={i + SHOWN === at} />)}</div></details>}</nav>
    <div className="st-act">
      <button type="button" className="st-lang" lang={other} onClick={() => setLang(other)} aria-label={other === "en" ? "English" : "ภาษาไทย"}>{other === "en" ? "EN" : "ไทย"}</button>
      {v ? <Who v={v} /> : asks && v === null && <Link className="st-in-b" href="/login">{t("Sign in")}</Link>}
      <button type="button" className="st-burger" aria-label={t("Menu")} aria-expanded={sheet} onClick={() => setSheet(true)}><Icon name="menu" size={24} /></button>
    </div></div>
    {sheet && <Modal sheet title={tx(site.title)} onClose={() => setSheet(false)}><nav className="st-sheet" aria-label={t("Menu")}>
      {menu.map((m, i) => <Entry key={i} m={m} on={i === at} onClick={() => setSheet(false)} />)}
      <div>{v ? <><Link href="/me">{t("My requests")}</Link><Link href="/me/profile">{t("My account")}</Link><button type="button" onClick={() => leaveSite().then(() => location.assign(home()))}>{t("Sign out")}</button></>
        : asks && <><Link href="/login">{t("Sign in")}</Link>{site.signUp !== false && <Link href="/signup">{t("Create an account")}</Link>}</>}
        <button type="button" lang={other} onClick={() => setLang(other)}>{other === "en" ? "English" : "ภาษาไทย"}</button></div></nav></Modal>}
  </header>;
}

const web = (u: string) => linkable(u) && !u.startsWith("/");
function Footer({ site }: { site: Site }) {
  const theme = useTheme(), c = site.contact ?? {}, at = siteNow(), foot = site.theme?.footer || theme.footer, org = site.org || theme.org;
  const links = (site.links ?? []).filter((l) => l.url && linkable(l.url) && tx(l.label)), has = tx(c.address) || c.phone || c.email || tx(c.hours);
  return <footer className="st-ft"><div className="st-wrap">
    <div className="st-ft-n"><b>{tx(site.title)}</b>{org && org !== tx(site.title) && <span>{org}</span>}{foot && <span>{foot}</span>}</div>
    {has && <div id="contact"><h2>{t("Contact")}</h2><ul>{tx(c.address) && <li className="pre">{tx(c.address)}</li>}{c.phone && <li><a href={`tel:${c.phone.replace(/[^\d+*#]/g, "")}`}>{c.phone}</a></li>}{c.email && <li><a href={`mailto:${c.email}`}>{c.email}</a></li>}{tx(c.hours) && <li className="pre">{tx(c.hours)}</li>}</ul></div>}
    {links.length > 0 && <div><h2>{t("Links")}</h2><ul>{links.map((l, i) => <li key={i}>{web(l.url) ? <a href={l.url} target="_blank" rel="noopener noreferrer">{tx(l.label)}</a> : <Link href={l.url}>{tx(l.label)}</Link>}</li>)}</ul></div>}
    <div><h2>{t("About this site")}</h2><ul>{site.notice && <li><Link href="/privacy">{t("Privacy notice")}</Link></li>}<li><Link href="/cookies">{t("Cookies")}</Link></li><li><Link href="/verify">{t("Check a letter")}</Link></li>
      {/* a full load: the pages for officials have another frame */}
      {site.staff && at && <li><a href={at.own ? "/staff" : withTenant(`/a/${encodeURIComponent(at.app)}/home`)}>{t("For officials")}</a></li>}</ul></div>
  </div></footer>;
}

/** The sign-in ended while a page was open: what was typed stays underneath. */
function Again() {
  const [on, setOn] = useState(false);
  useEffect(() => { const f = () => setOn(true); if (sessionEnded()) f(); window.addEventListener(SESSION_ENDED, f); return () => window.removeEventListener(SESSION_ENDED, f); }, []);
  if (!on) return null;
  const back = () => { setOn(false); sessionBack(); };
  const without = () => leaveSite().then(back);
  return <Modal title={t("Please sign in again")} onClose={without}><div className="st-form">
    <p>{t("You were signed out because too much time passed. The page stays open, and what you typed is kept.")}</p>
    <SignInForm onDone={back} /><button type="button" className="link" onClick={without}>{t("Go on without signing in")}</button></div></Modal>;
}

export default function SiteShell({ children }: { children: React.ReactNode }) {
  const theme = useTheme(), { site, off, error, preview, again } = useSite(), path = usePagePath(), busy = useWaiting();
  // which site it is, and who is here, only the browser knows
  const [ready, setReady] = useState(false);
  useEffect(() => { document.documentElement.lang = currentLang(); setReady(true); }, []);
  // an app is no page of the system: its bar is light until its look says otherwise
  useEffect(() => { if (site) applyOwn(theme, { header: "#ffffff" }, site.theme); }, [theme, site]);
  const menu = useMemo(() => (site ? siteMenu(site) : []), [site]);
  const seen = useRef(path);
  useEffect(() => { if (seen.current === path) return; seen.current = path; if (!location.hash) window.scrollTo(0, 0); document.getElementById("main")?.focus({ preventScroll: true }); }, [path]);
  if (!ready) return null;
  if (!site) {
    if (!error || preview) return <div className="st-root st-wait" role="status" aria-label={t("Loading…")}><i /></div>;
    return <div className="st-root st-off"><main><h1>{t(off ? "This site is not open" : "The site cannot be shown now")}</h1><p>{t(off ? "It was not published yet, or it was closed. Ask the office you want to reach." : "Try again in a moment.")}</p>
      {!off && <button className="btn" onClick={again}>{t("Try again")}</button>}</main></div>;
  }
  return <Outside.Provider value={EVERYONE}><div className="st-root">
    <a className="skip" href="#main">{t("Skip to content")}</a>
    <Header site={site} menu={menu} at={siteMenuAt(menu, path)} />
    {busy && <div className="wait" role="progressbar" aria-label={t("Loading…")}><i /></div>}
    <main id="main" className="main st-main" tabIndex={-1}>{children}</main>
    <Footer site={site} />
    <Again /><Suspense><ById /></Suspense>
  </div></Outside.Provider>;
}
