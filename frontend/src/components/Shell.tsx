"use client";
// The frame of every page: a bar that says which app one is in and leads to
// the others (AppSwitch), and at the side the few entries of that app. People
// only see the apps their roles open (lib/menus.ts).
import { workCounts } from "@/lib/worklist";
import { currentLang, setLang, t } from "@/lib/i18n";
import { clockRuns } from "./ClockFailures";
import SubTabs from "./SubTabs";
import PublicShell from "./PublicShell";
import SignInAgain from "./SignInAgain";
import Dropdown from "@lowcode/ui/Dropdown";
import Icon from "@lowcode/ui/Icon";
import Mark from "@lowcode/ui/Mark";
import AppSign from "@/components/AppSign";
import ById from "./ById";
import IdleNotice from "./IdleNotice";
import { appKey, herePath, outside, setDraft, tenant, withTenant } from "@/lib/tenant";
import { NewsBar } from "./News";
import { Foot, NoticeBar } from "./Notice";
import { useNotice } from "@/lib/privacy";
import { AppMenuNav, appEntries, HeaderSearch, Shortcuts, YearSwitch } from "./AppNav";
import { AppView, partLook, roleText, tx, useApp } from "@/lib/app";
import { appOf, hasPage, isAt, only, PICTURE } from "@/lib/menus";
import { cameFrom, into, stayIn, useMenus } from "@/lib/useMenus";
import AppSwitch, { hrefOf } from "./AppSwitch";
import Link from "@/components/TLink";
import { keyOf, same } from "@/lib/href";
import { usePagePath, useRouter, useSearchParams } from "@/lib/nav";
import { Fragment, Suspense, useEffect, useRef, useState } from "react";
import { api, Incident, Notification, WORK_CHANGED } from "@/lib/api";
import { signOut } from "@/lib/oidc";
import { useIds } from "@/lib/useIds";
import { useSession } from "@/lib/useSession";
import { setInstall } from "@/lib/install";
import { visited } from "@/lib/recent";
import { useWaiting } from "@lowcode/core/waiting";
import { applyAppTheme, applyOwn, inDesigner, myLook, setMyLook, usePlainSize, useShown, useTheme } from "@lowcode/look/theme";
import { appBase, over } from "@lowcode/look/design";
import { useRoleNames } from "@/lib/rolenames";
import { setViewAs, viewingAs } from "@/lib/access";
import type { Session } from "@/lib/api";

/** Pages anybody may read; the page about cookies too, for who is not signed in. */
const forAll = (path: string, s: Session | null | undefined) => /^\/public(\/|$)/.test(path) || (path === "/cookies" && s === null);

function Bell() {
  const [n, setN] = useState(0);
  useEffect(() => {
    let dead = false;
    const f = () => api.get<Notification[]>("/api/notifications").then((x) => !dead && setN((x ?? []).filter((y) => !y.read).length)).catch(() => {});
    f();
    const id = setInterval(f, 30000);
    return () => { dead = true; clearInterval(id); };
  }, []);
  const say = n ? `${t("Notifications")} (${n} ${t("not read")})` : t("Notifications");
  return <Link href="/notifications" className="hdr-i" aria-label={say} title={say}><Icon name="bell" size={22} />{n > 0 && <b className="hdr-n">{n > 9 ? "9+" : n}</b>}</Link>;
}

/** Light or dark, for this person on this device. */
function Night() {
  const [dark, setDark] = useState(false);
  useEffect(() => {
    const see = () => setDark(document.documentElement.dataset.theme === "dark"), o = new MutationObserver(see);
    see(); o.observe(document.documentElement, { attributeFilter: ["data-theme"] });
    return () => o.disconnect();
  }, []);
  const say = t(dark ? "Light page" : "Dark page");
  return <button type="button" className="hdr-i hdr-wide" aria-label={say} title={say} onClick={() => setMyLook({ ...myLook(), mode: dark ? "light" : "dark" })}><Icon name={dark ? "sun" : "moon"} size={22} /></button>;
}

/** The letters a person is shown with: of the name, or of the address. */
export const letters = (name = "") => {
  const words = name.replace(/@.*/, "").split(/[\s._-]+/).filter(Boolean), one = (w?: string) => (w ? Array.from(w).find((c) => /[\p{L}\p{N}]/u.test(c) && !/[เแโใไ]/.test(c)) ?? "" : "");
  return (one(words[0]) + (words.length > 1 ? one(words[words.length - 1]) : "")).toUpperCase() || "?";
};

/** The person at the right end: their page, the language, the way out. */
function Me({ name, org }: { name: string; org?: string }) {
  const [open, setOpen] = useState(false), box = useRef<HTMLDivElement>(null), path = usePagePath(), other = currentLang() === "th" ? "en" : "th";
  useEffect(() => setOpen(false), [path]);
  useAway(box, () => setOpen(false));
  return <div className="hdr-me" ref={box}>
    <button type="button" className="hdr-av" aria-haspopup="menu" aria-expanded={open} aria-label={`${t("My account")}: ${name}`} title={name} onClick={() => setOpen(!open)}><span aria-hidden>{letters(name)}</span></button>
    {open && <div className="sw-menu me-menu" role="menu">
      <div className="me-who"><b>{name}</b>{org && <span>{org}</span>}</div>
      <Link href="/profile" role="menuitem"><Icon name="person" />{t("Profile")}</Link>
      <Link href="/my-data" role="menuitem"><Icon name="lock" />{t("My personal data")}</Link>
      <button type="button" role="menuitem" lang={other} onClick={() => setLang(other)}><Icon name="globe" />{other === "en" ? "English" : "ภาษาไทย"}</button>
      <button type="button" role="menuitem" onClick={() => signOut()}><Icon name="out" />{t("Sign out")}</button>
    </div>}
  </div>;
}

/** Something opened closes by a click beside it, or by Escape. */
function useAway(box: React.RefObject<HTMLElement | null>, shut: () => void) {
  const f = useRef(shut); f.current = shut;
  useEffect(() => {
    const m = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) f.current(); }, k = (e: KeyboardEvent) => { if (e.key === "Escape") f.current(); };
    document.addEventListener("mousedown", m); document.addEventListener("keydown", k);
    return () => { document.removeEventListener("mousedown", m); document.removeEventListener("keydown", k); };
  }, [box]);
}

function useCounts(ws: string, me?: string) {
  const [c, setC] = useState<{ work?: number; incidents?: number }>({});
  const path = usePagePath();
  useEffect(() => {
    if (!me) return;
    // everything the person can act on now: theirs, and what waits for their team
    const f = () => {
      if (ws === "workspace") workCounts().then((x) => setC({ work: x.all })).catch(() => {});
      if (ws === "operations") Promise.all([api.get<Incident[] | null>("/api/incidents?status=open").then((x) => x?.length ?? 0, () => 0), clockRuns()]).then(([n, xs]) => setC({ incidents: n + xs.length }));
    };
    f();
    window.addEventListener(WORK_CHANGED, f);
    return () => window.removeEventListener(WORK_CHANGED, f);
  }, [ws, path, me]);
  return c;
}

/** What one sees while looking at the draft of an app. */
function DraftBar({ app }: { app: AppView }) {
  return <div className="viewas">{t("Preview of the draft")} <b>{tx(app.name)}</b>, <span className="va-dd"><Dropdown placeholder="Seen as yourself" value={app.roles.length === 1 ? app.roles[0].key : undefined} options={[{ value: "", label: t("Seen as yourself") }, ...(app.allRoles ?? []).map((r) => ({ value: r.key, label: `${t("seen as")} ${tx(r.name) || r.key}` }))]}
      onChange={(v) => { setDraft({ app: app.key, id: app.id, as: v || undefined }); location.assign(withTenant(`/a/${app.key}/home`)); }} /></span>, {t("no case can be opened from here")}{" "}
    <button className="link" onClick={() => { const k = app.key; setDraft(null); location.assign(withTenant(`/designer/apps/${k}?tab=publish`)); }}>{t("Stop")}</button></div>;
}

/** A line under the header while a page has nothing to show yet; what comes at once shows none. */
function Waiting() {
  const on = useWaiting();
  return on ? <div className="wait" role="progressbar" aria-label={t("Loading…")}><i /></div> : null;
}

/** Keeps the app one is in for this step of the history, also when only the words after the ? change. */
function Stay({ path, app, read }: { path: string; app: string; /** the rights are known, and so whether the app is theirs */ read: boolean }) {
  const q = useSearchParams().toString();
  useEffect(() => { const came = cameFrom(), k = only(path) || !came || (read && hasPage(path, came) === false) ? app : came; stayIn(k); }, [path, app, read, q]);
  return null;
}

export default function Shell({ children }: { children: React.ReactNode }) {
  const s = useSession();
  const theme = useTheme();
  const named = useRoleNames(s?.id);
  const asRole = typeof window !== "undefined" ? viewingAs() : "";
  const path = usePagePath(); // one page stays one page when its address turns to ids: counted once, and the menu stays open
  const router = useRouter();
  useIds();
  const [nav, setNav] = useState(false); // the side menu on narrow screens
  // the tenant is known only in the browser: render nothing until then, so the
  // server page and the first browser render match (no second copy left behind)
  const [ready, setReady] = useState(false);
  useEffect(() => { document.documentElement.lang = currentLang(); setReady(true); }, []);
  const was = useRef(false); // someone was signed in on this page: they signed out themselves
  useEffect(() => {
    if (s) was.current = true;
    if (forAll(path, s) || outside()) return;
    if (tenant() && s === null && !path.startsWith("/login") && !path.startsWith("/signup") && !path.startsWith("/auth/")) router.replace(was.current || path === "/" || (path === "/home" && !appKey()) ? "/login" : `/login?next=${encodeURIComponent(herePath())}`);
  }, [s, path, router]);
  const [off, setOff] = useState(false); // the side menu put away on a wide screen
  useEffect(() => { try { setOff(localStorage.getItem("cm.side") === "off"); } catch { /* storage blocked */ } }, []);
  const fold = () => {
    if (window.matchMedia("(max-width: 860px)").matches || inApp) return setNav(!nav);
    setOff(!off); try { localStorage.setItem("cm.side", off ? "on" : "off"); } catch { /* storage blocked */ }
  };
  // which pages are used: the kind of page, without the person
  useEffect(() => { if (s?.id && tenant() && !/^\/(public|login|signup|auth)(\/|$)/.test(path)) api.post("/api/page-use", { page: path }).catch(() => {}); }, [s?.id, path]);
  useEffect(() => setNav(false), [path]);
  useEffect(() => {
    if (!nav) return;
    const h = (e: KeyboardEvent) => e.key === "Escape" && setNav(false);
    document.addEventListener("keydown", h);
    return () => document.removeEventListener("keydown", h);
  }, [nav]);
  const { inApp: withApp, app, error: appError } = useApp(!!s);
  const { apps, news, read, mine, entries: entriesOf } = useMenus(s);
  const ws = appOf(path, mine, ready ? cameFrom() : null), items = entriesOf(ws);
  const [notice, setNotice] = useNotice(s?.id);
  const counts = useCounts(withApp ? "" : ws.key, s?.id);
  const part = partLook(app), open4all = ready && forAll(path, s);
  useEffect(() => { // the look of the app, and of the micro app the page is about, on top of that of the organisation
    if (app) { applyAppTheme(theme, app.theme, part); document.title = tx(app.name); } else if (!withApp && !open4all) applyOwn(theme);
  }, [app, part, withApp, theme, open4all]);
  useEffect(() => {
    if (ready && tenant() && (app || !withApp)) setInstall(app?.key, app?.theme?.accent || theme.accent, app ? over(appBase(theme), app.theme).header || theme.header : theme.header);
  }, [ready, app, withApp, theme, s?.id]);
  usePlainSize(/^\/(studio|designer|explore)\b/.test(path));
  const look = useShown(), logo = look.logo, first = tx(app?.name);

  // where one was last, for the first page: entries of the menu outside the apps
  useEffect(() => {
    const i = !withApp && path !== "/home" && ws.items.find((x) => x.href === path && !x.platform);
    if (s?.id && i) visited(tenant(), s.id, { href: i.href, label: i.label, area: ws.name });
  }, [s?.id, path, withApp, ws]);

  // pages outside a tenant (the sign-in entry, the platform page) and the sign-in pages have no shell
  if (!ready) return null;
  if (!tenant() || outside() || path.startsWith("/login") || path.startsWith("/signup") || path.startsWith("/auth/")) return <>{children}</>;
  if (forAll(path, s)) return <PublicShell>{children}</PublicShell>;
  if (!s) return null;
  // inside an app the studio uses its own tabs and the full width
  const inApp = /^\/studio\/[^/]+\/[^/]+/.test(path) || /^\/designer\/forms\/[^/]+/.test(path) || /^\/work\/[^/]+/.test(path);
  // what the search and the pins know: the menu of the app, or that of every app of the platform
  const entries = withApp ? appEntries(app) : mine.flatMap((a) => entriesOf(a).map((i) => ({ key: i.href, label: t(i.label), href: i.href, group: t(a.name), out: i.platform }))).filter((x, n, all) => all.findIndex((y) => y.key === x.key) === n);

  const at = appKey(); // the id, or the name of an old address
  const sign = withApp && app && <AppSign name={first} logo={logo} sign={look.design?.sign} size={28} />;
  const brand = <>{logo ? <img className="hdr-logo" src={logo} alt="" /> : <Mark size={28} />}<b>{theme.product || "Case Management"}</b></>;

  return (
    <div className={"shell" + (withApp ? " shell-app" : "") + (inApp ? " shell-wide" : "") + (off && !inApp ? " side-off" : "")}>
      <SignInAgain /><IdleNotice me={s.id} /><Suspense><ById me={s.id} /></Suspense>{!withApp && <Suspense><Stay path={path} app={ws.key} read={read} /></Suspense>}
      <a className="skip" href="#main">{t("Skip to content")}</a>
      <header className="hdr">
        <button className="hdr-menu" aria-label={t(nav || (!off && !inApp) ? "Put the menu away" : "Menu")} aria-expanded={inApp ? nav : nav || !off} aria-controls="side" onClick={fold}><Icon name={nav ? "close" : "menu"} size={22} /></button>
        {!withApp && <Link href="/home" className="hdr-brand" aria-label={theme.product || "Case Management"}>{brand}</Link>}
        <AppSwitch short={withApp ? tx(app?.short) : undefined} name={withApp ? first || (appError ? t("Choose an app") : "") : t(ws.name)} sign={sign} here={withApp ? `/${keyOf("app", at)}` : ws.key} apps={apps} mine={mine} first={(a) => entriesOf(a)[0]} accent={theme.accent} />
        {theme.org && <span className="hdr-org">{theme.org}</span>}
        <HeaderSearch entries={entries} me={s.id} />
        <Link href="/search" className="hdr-i hdr-small" aria-label={t("Search")}><Icon name="search" size={22} /></Link>
        <YearSwitch app={app} className="hdr-year" />
        <div className="hdr-user">
          <Bell />
          <Night />
          <Me name={s.name} org={theme.org} />
        </div>
      </header>
      {nav && <div className="side-bg" onClick={() => setNav(false)} />}
      {(!inApp || nav) && (
        <aside id="side" className={"side" + (nav ? " open" : "") + (inApp ? " side-app" : "")}>
          {withApp && app && <Suspense><AppMenuNav app={app} /></Suspense>}
          {withApp && app?.mayEdit && !app.preview && <a className="side-a side-edit" href={withTenant(`/designer/apps/${app.key}`)}><span>{t("Change this app")}</span></a>}
          {withApp && !app?.preview && apps.filter((a) => a.id === at || same("app", a.key, at)).map((a) => <Fragment key={a.key}>
            {a.duties?.some((d) => ["owner", "auditor", "dpo"].includes(d)) && <a className="side-a" href={withTenant(`/admin/audit?app=${a.key}`)}><span>{t("Audit log")}</span></a>}
            {a.duties?.includes("dpo") && <a className="side-a" href={withTenant("/admin/privacy")}><span>{t("Personal data")}</span></a>}</Fragment>)}
          {!withApp && items.map((i) => {
            const on = isAt(i, path), c = "side-a" + (on ? " on" : ""), n = i.count && counts[i.count];
            const inner = <><i className="side-i"><Icon name={PICTURE[i.href] ?? "page"} /></i><span>{t(i.label)}</span>{n ? <span className="side-n">{n}</span> : null}</>;
            return i.platform ? <a key={i.href} href={hrefOf(i)} data-anew className={c}>{inner}</a> : <Link key={i.href} href={only(i.href) ? i.href : into(i.href, ws.key)} className={c} aria-current={on ? "page" : undefined}>{inner}</Link>;
          })}
          {(withApp || ws.key === "workspace") && <Shortcuts entries={entries} me={s.id} />}
          <div className="side-more">
            <YearSwitch app={app} className="side-year" />
            <div className="side-h">{s.name}</div>
            <button className="side-a" onClick={() => setLang(currentLang() === "th" ? "en" : "th")}><span>{currentLang() === "th" ? "English" : "ภาษาไทย"}</span></button>
            <Link href="/notifications" className="side-a"><span>{t("Notifications")}</span></Link>
            <Link href="/profile" className="side-a"><span>{t("Profile")}</span></Link>
            <button className="side-a" onClick={() => signOut()}><span>{t("Sign out")}</span></button>
          </div>
        </aside>
      )}
      <Waiting />
      <main className="main" id="main" tabIndex={-1}>
        {asRole && <div className="viewas">{t("Viewing as")} <b>{asRole.split(",").map(roleText).join(", ")}</b>, {t("read-only preview")} <button className="link" onClick={() => setViewAs("")}>{t("Stop")}</button></div>}
        {app?.preview && !inDesigner() && <DraftBar app={app} />}
        {app?.paused && !app.preview && <div className="viewas">{t("This app is closed: only those who look after it can see it.")}</div>}
        {!/^\/(news|studio|designer|admin)\b/.test(path) && <NewsBar l={news} />}
        {!/^\/(studio|designer|admin|my-data|cookies|(work|cases)\/.)/.test(path) && !app?.preview && <NoticeBar n={notice} set={setNotice} />}
        {!withApp && <SubTabs />}
        {withApp && !app ? appError && <div className="page"><div className="wq-empty"><h1>{t("You cannot open this app")}</h1><p>{t("Ask whoever looks after it to let you in.")}</p><a className="btn" href={withTenant("/home")}>{t("Go to my work")}</a></div></div> : named && children}
        {!inApp && !/^\/(studio|designer|admin)\b/.test(path) && (!withApp || app) && <Foot n={app?.preview ? null : notice} set={setNotice} />}
      </main>
    </div>
  );
}
