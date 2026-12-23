"use client";
// UI shell: a workspace switcher in the header (Workspace, Operations,
// Studio, Admin) and one short side navigation per workspace. People only
// see the workspaces their roles open.
import { currentLang, setLang, t } from "@/lib/i18n";
import SubTabs from "./SubTabs";
import PublicShell from "./PublicShell";
import SignInAgain from "./SignInAgain";
import Dropdown from "@lowcode/ui/Dropdown";
import Icon from "@lowcode/ui/Icon";
import Mark from "@lowcode/ui/Mark";
import AppSign from "@/components/AppSign";
import IdleNotice from "./IdleNotice";
import { appKey, herePath, outside, setDraft, tenant, withTenant } from "@/lib/tenant";
import { NewsBar } from "./News";
import { Foot, NoticeBar } from "./Notice";
import { useNotice } from "@/lib/privacy";
import { useNews } from "@/lib/news";
import { AppMenuNav, appEntries, HeaderSearch, Shortcuts, YearSwitch } from "./AppNav";
import { AppView, MyApp, partLook, tx, useApp } from "@/lib/app";
import Link from "@/components/TLink";
import { usePathname, useRouter } from "@/lib/nav";
import { Fragment, Suspense, useEffect, useRef, useState } from "react";
import { api, Incident, Notification, Work, WORK_CHANGED } from "@/lib/api";
import { signOut } from "@/lib/oidc";
import { has, useSession } from "@/lib/useSession";
import { setInstall } from "@/lib/install";
import { visited } from "@/lib/recent";
import { useWaiting } from "@lowcode/core/waiting";
import { applyAppTheme, applyOwn, inDesigner, myLook, setMyLook, usePlainSize, useShown, useTheme } from "@lowcode/look/theme";
import { appBase, over } from "@lowcode/look/design";
import { isHex } from "@lowcode/core/colour";
import { useRoleNames } from "@/lib/rolenames";
import { setViewAs, useMyAccess, viewingAs } from "@/lib/access";
import type { Session } from "@/lib/api";

/** Pages anybody may read; the page about cookies too, for who is not signed in. */
const forAll = (path: string, s: Session | null | undefined) => /^\/public(\/|$)/.test(path) || (path === "/cookies" && s === null);

type Item = { href: string; label: string; count?: "work" | "incidents"; exact?: boolean; area?: string; roles?: string[]; group?: string; also?: string; /** also open to who has one of these duties in an app */ duties?: string[] };
type WS = { key: string; name: string; who: string; home: string; roles?: string[]; match: (p: string) => boolean; items: Item[] };

export const WORKSPACES: WS[] = [
  {
    key: "workspace", name: "Workspace", who: "Submit cases and do your work", home: "/home",
    match: (p) => /^\/(home|work|cases|documents|calendar|news|profile|my-data|cookies|notifications|dashboards|explore|alerts)(\/|$)/.test(p) || p === "/",
    items: [
      { href: "/home", label: "Home" }, { href: "/work", label: "My work", count: "work" },
      { href: "/cases", label: "Cases" }, { href: "/documents", label: "Documents" }, { href: "/calendar", label: "Calendar of activities" }, { href: "/news", label: "News" }, { href: "/dashboards", label: "Dashboards", area: "dashboards" },
      { href: "/explore", label: "Explore", area: "explore" }, { href: "/alerts", label: "Alert rules", area: "explore" },
    ],
  },
  {
    key: "operations", name: "Operations", who: "Follow up and manage the work", home: "/supervisor", roles: ["cm:supervisor"],
    match: (p) => /^\/(supervisor|ops|incidents)(\/|$)/.test(p),
    items: [
      { href: "/supervisor", label: "Overview" }, { href: "/ops/monitor", label: "Flow monitor" }, { href: "/ops/cases", label: "Cases" },
      { href: "/ops/queues", label: "Work queues", also: "/ops/rules" },
      { href: "/incidents", label: "Incidents", count: "incidents" },
    ],
  },
  {
    key: "studio", name: "Studio", who: "Build and publish apps", home: "/designer/apps", roles: ["cm:designer", "cm:approver"],
    match: (p) => /^\/(studio|designer)(\/|$)/.test(p),
    items: [
      { href: "/designer/apps", label: "Apps" }, { href: "/studio", label: "Micro apps", exact: true }, { href: "/designer/forms", label: "Forms" }, { href: "/admin/lists", label: "Lists of choices", roles: ["cm:designer"] }, { href: "/designer/screens", label: "Screens" }, { href: "/dashboards", label: "Dashboards", area: "dashboards" },
    ],
  },
  {
    key: "admin", name: "Admin", who: "Users, settings and data", home: "/admin/users", roles: ["cm:admin", "cm:supervisor", "cm:orgadmin", "cm:auditor"],
    match: (p) => /^\/admin(\/|$)/.test(p),
    items: [
      { group: "People", href: "/admin/users", label: "Users & queues" }, { group: "People", href: "/admin/access", label: "Access" },
      { group: "People", href: "/admin/organizations", label: "Organisations", roles: ["cm:admin"] },
      { group: "People", href: "/admin/org-users", label: "Organisation users", roles: ["cm:admin", "cm:orgadmin"] },
      { group: "People", href: "/admin/registrations", label: "Registrations", roles: ["cm:admin", "cm:orgadmin"] },
      { group: "People", href: "/admin/visitors", label: "Accounts for visitors", roles: ["cm:admin"] },
      { group: "Settings", href: "/admin/theme", label: "Theme" }, { group: "Settings", href: "/admin/mail", label: "E-mail", roles: ["cm:admin"] }, { group: "Settings", href: "/admin/calendar", label: "Business calendar" }, { group: "Settings", href: "/admin/rounds", label: "Rounds for new cases", roles: ["cm:admin"], duties: ["owner"] }, { group: "Settings", href: "/admin/files", label: "Files" },
      { group: "Settings", href: "/admin/security", label: "Sign-in security", roles: ["cm:admin"] },
      { group: "Data and other systems", href: "/admin/integrations", label: "Integrations" }, { group: "Data and other systems", href: "/admin/observability", label: "Data sources" },
      { group: "Data and other systems", href: "/admin/lists", label: "Lists of choices", roles: ["cm:admin", "cm:designer"], area: "lists" }, { group: "Data and other systems", href: "/admin/import", label: "Import" }, { group: "Data and other systems", href: "/admin/migration", label: "Version migration" },
      { group: "Records", href: "/admin/system", label: "State of the system", roles: ["cm:admin"] },
      { group: "Records", href: "/admin/audit", label: "Audit log", roles: ["cm:admin", "cm:auditor"], duties: ["owner", "auditor", "dpo"] },
      { group: "Records", href: "/admin/evidence", label: "Evidence", roles: ["cm:admin", "cm:auditor"] },
      { group: "Records", href: "/admin/privacy", label: "Personal data", roles: ["cm:admin", "cm:auditor"], duties: ["dpo"] }, { group: "Records", href: "/admin/signins", label: "Sign-in log", roles: ["cm:admin", "cm:auditor"] },
    ],
  },
];

/** The picture beside an entry of the menu. */
export const PICTURE: Record<string, string> = {
  "/home": "house", "/work": "inbox", "/cases": "folder", "/documents": "page", "/calendar": "calendar", "/news": "news", "/dashboards": "chart", "/explore": "search", "/alerts": "bell",
  "/supervisor": "target", "/ops/monitor": "wave", "/ops/cases": "folder", "/ops/queues": "layers", "/incidents": "flag",
  "/designer/apps": "box", "/studio": "layers", "/designer/forms": "form", "/admin/lists": "list", "/designer/screens": "page",
  "/admin/users": "people", "/admin/access": "lock", "/admin/organizations": "building", "/admin/org-users": "people", "/admin/registrations": "plus", "/admin/visitors": "person", "/admin/theme": "sun", "/admin/mail": "mail",
  "/admin/calendar": "calendar", "/admin/rounds": "clock", "/admin/security": "shield", "/admin/integrations": "link", "/admin/observability": "wave", "/admin/import": "box", "/admin/migration": "layers",
  "/admin/audit": "book", "/admin/evidence": "check", "/admin/privacy": "person", "/admin/signins": "clock", "/admin/system": "wave",
};

export const allowed = (w: WS, s: Session) => !w.roles || w.roles.some((r) => has(s, r));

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
  return <Link href="/notifications" className="hdr-i" aria-label={say} title={say}><Icon name="bell" size={22} />{n > 0 && <b className="hdr-n">{n > 99 ? "99+" : n}</b>}</Link>;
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
  const [open, setOpen] = useState(false), box = useRef<HTMLDivElement>(null), path = usePathname(), other = currentLang() === "th" ? "en" : "th";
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
  const path = usePathname();
  useEffect(() => {
    if (!me) return;
    // everything the person can act on now: theirs, and what waits for their team
    const f = () => {
      if (ws === "workspace") api.get<Work[]>("/api/work").then((x) => setC({ work: (x ?? []).length })).catch(() => {});
      if (ws === "operations") api.get<Incident[]>("/api/incidents?status=open").then((x) => setC({ incidents: (x ?? []).length })).catch(() => {});
    };
    f();
    window.addEventListener(WORK_CHANGED, f);
    return () => window.removeEventListener(WORK_CHANGED, f);
  }, [ws, path, me]);
  return c;
}

/** The apps a person can open: the app switcher of the header. */
function useMyApps(me?: string): MyApp[] {
  const [a, setA] = useState<MyApp[]>([]);
  useEffect(() => { if (me && tenant()) api.get<MyApp[]>("/api/my/apps").then((x) => setA(x ?? [])).catch(() => {}); }, [me]);
  return a;
}

/** What one sees while looking at the draft of an app. */
function DraftBar({ app }: { app: AppView }) {
  return <div className="viewas">{t("Preview of the draft")} <b>{tx(app.name)}</b>, <span className="va-dd"><Dropdown placeholder="Seen as yourself" value={app.roles.length === 1 ? app.roles[0].key : undefined} options={(app.allRoles ?? []).map((r) => ({ value: r.key, label: `${t("seen as")} ${tx(r.name) || r.key}` }))}
      onChange={(v) => { setDraft({ app: app.key, as: v || undefined }); location.assign(withTenant(`/a/${app.key}/home`)); }} /></span>, {t("no case can be opened from here")}{" "}
    <button className="link" onClick={() => { const k = app.key; setDraft(null); location.assign(withTenant(`/designer/apps/${k}?tab=publish`)); }}>{t("Stop")}</button></div>;
}

/** A line under the header while a page has nothing to show yet; what comes at once shows none. */
function Waiting() {
  const on = useWaiting();
  return on ? <div className="wait" role="progressbar" aria-label={t("Loading…")}><i /></div> : null;
}

export default function Shell({ children }: { children: React.ReactNode }) {
  const s = useSession();
  const theme = useTheme();
  const acc = useMyAccess(), named = useRoleNames(s?.id);
  const asRole = typeof window !== "undefined" ? viewingAs() : "";
  const path = usePathname();
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [nav, setNav] = useState(false); // the side menu on narrow screens
  // the tenant is known only in the browser: render nothing until then, so the
  // server page and the first browser render match (no second copy left behind)
  const [ready, setReady] = useState(false);
  useEffect(() => { document.documentElement.lang = currentLang(); setReady(true); }, []);
  const menuRef = useRef<HTMLDivElement>(null);
  const was = useRef(false); // someone was signed in on this page: they signed out themselves
  useEffect(() => {
    if (s) was.current = true;
    if (forAll(path, s) || outside()) return;
    if (tenant() && s === null && !path.startsWith("/login") && !path.startsWith("/signup") && !path.startsWith("/auth/")) router.replace(was.current || path === "/" || (path === "/home" && !appKey()) ? "/login" : `/login?next=${encodeURIComponent(herePath())}`);
  }, [s, path, router]);
  useAway(menuRef, () => setOpen(false));
  const [off, setOff] = useState(false); // the side menu put away on a wide screen
  useEffect(() => { try { setOff(localStorage.getItem("cm.side") === "off"); } catch { /* storage blocked */ } }, []);
  const fold = () => {
    if (window.matchMedia("(max-width: 860px)").matches || inApp) return setNav(!nav);
    setOff(!off); try { localStorage.setItem("cm.side", off ? "on" : "off"); } catch { /* storage blocked */ }
  };
  // which pages are used: the kind of page, without the person
  useEffect(() => { if (s?.id && tenant() && !/^\/(public|login|signup|auth)(\/|$)/.test(path)) api.post("/api/page-use", { page: path }).catch(() => {}); }, [s?.id, path]);
  useEffect(() => { setOpen(false); setNav(false); }, [path]);
  useEffect(() => {
    if (!nav) return;
    const h = (e: KeyboardEvent) => e.key === "Escape" && setNav(false);
    document.addEventListener("keydown", h);
    return () => document.removeEventListener("keydown", h);
  }, [nav]);
  const ws = WORKSPACES.find((w) => w.match(path)) ?? WORKSPACES[0];
  const { inApp: withApp, app, error: appError } = useApp(!!s);
  const apps = useMyApps(s?.id);
  const news = useNews(s?.id);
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
    const i = !withApp && path !== "/home" && ws.items.find((x) => x.href === path);
    if (s?.id && i) visited(tenant(), s.id, { href: i.href, label: i.label, area: ws.name });
  }, [s?.id, path, withApp, ws]);

  // pages outside a tenant (the sign-in entry, the platform page) and the sign-in pages have no shell
  if (!ready) return null;
  if (!tenant() || outside() || path.startsWith("/login") || path.startsWith("/signup") || path.startsWith("/auth/")) return <>{children}</>;
  if (forAll(path, s)) return <PublicShell>{children}</PublicShell>;
  if (!s) return null;
  const byDuty = (i: Item) => !!i.duties && apps.some((a) => a.duties?.some((d) => i.duties!.includes(d)));
  const keeps = !!acc?.areas.lists; // looks after a list, whatever the role
  const homeOf = (w: WS) => (w.key === "admin" && keeps && !allowed(w, s) && !w.items.some(byDuty) ? "/admin/lists" : w.home);
  // workspaces follow access policies once loaded (roles as a fallback)
  const areaOf: Record<string, string> = { operations: "operations", studio: "studio" };
  const mine = WORKSPACES.filter((w) => {
    if (asRole && w.key === "admin") return false;
    const area = areaOf[w.key];
    if (area && acc) return acc.areas[area] && acc.areas[area] !== "none";
    if (w.key === "admin" && (w.items.some(byDuty) || keeps)) return true;
    return allowed(w, s);
  });
  // inside an app the studio uses its own tabs and the full width
  const inApp = /^\/studio\/[^/]+\/[^/]+/.test(path) || /^\/designer\/forms\/[^/]+/.test(path) || /^\/work\/[^/]+/.test(path);
  const seen = (i: Item) => {
    if (i.href === "/news" && !news?.items.length && !news?.mayWrite && !news?.mayApprove) return false;
    if (byDuty(i) || (i.area === "lists" && keeps)) return true;
    if (ws.key === "admin" && !has(s, "cm:admin") && !has(s, "cm:supervisor")) return !!i.roles?.some((r) => has(s, r));
    if (i.roles && !i.roles.some((r) => has(s, r))) return false;
    if (i.area === "explore") return acc ? !!acc.explore : has(s, "cm:admin") || has(s, "cm:supervisor");
    return !i.area || !acc || (acc.areas[i.area] && acc.areas[i.area] !== "none");
  };
  const entries = withApp ? appEntries(app) : ws.items.filter(seen).map((i) => ({ key: i.href, label: t(i.label), href: i.href, group: i.group && t(i.group) }));
  const active = (i: Item) => (i.exact ? path === i.href : path === i.href || path === i.also || path.startsWith(i.href + "/"));

  const brand = withApp ? <>{app && <AppSign name={first} logo={logo} sign={look.design?.sign} size={30} />}<b>{first}</b></> : <>{logo ? <img className="hdr-logo" src={logo} alt="" /> : <Mark size={28} />}<b>{theme.product || "Case Management"}</b></>;
  const others = mine.length + apps.length > 1;

  return (
    <div className={"shell" + (withApp ? " shell-app" : "") + (inApp ? " shell-wide" : "") + (off && !inApp ? " side-off" : "")}>
      <SignInAgain /><IdleNotice me={s.id} />
      <a className="skip" href="#main">{t("Skip to content")}</a>
      <header className="hdr">
        <button className="hdr-menu" aria-label={t(nav || (!off && !inApp) ? "Put the menu away" : "Menu")} aria-expanded={inApp ? nav : nav || !off} aria-controls="side" onClick={fold}><Icon name={nav ? "close" : "menu"} size={22} /></button>
        <Link href="/home" className="hdr-brand">{brand}</Link>
        {theme.org && <span className="hdr-org">{theme.org}</span>}
        <HeaderSearch entries={entries} me={s.id} />
        <Link href="/search" className="hdr-i hdr-small" aria-label={t("Search")}><Icon name="search" size={22} /></Link>
        <YearSwitch app={app} className="hdr-year" />
        <div className="hdr-user">
          <Bell />
          <Night />
          {others && <div className="sw-wrap" ref={menuRef}>
            <button type="button" className={"hdr-i switch" + (withApp ? " sw-said" : "")} aria-haspopup="menu" aria-expanded={open} aria-label={t("Apps and workspaces")} title={t("Apps and workspaces")} onClick={() => setOpen(!open)}><span className="sw-grid" aria-hidden>{Array.from({ length: 9 }, (_, i) => <i key={i} />)}</span>{withApp && <span className="sw-word">{t("Other apps")}</span>}</button>
            {open && (
              <div className="sw-menu" role="menu">
                {apps.length > 0 && <div className="sw-h">{t("Apps")}</div>}
                {apps.map((a) => (
                  <a key={a.key} href={withTenant(`/a/${a.key}/home`)} role="menuitem" className={"sw-app" + (a.key === appKey() ? " on" : "")}>
                    <span className="sw-sign" style={{ ["--cds-interactive" as string]: isHex(a.theme?.accent) ? a.theme!.accent : theme.accent }}><AppSign name={tx(a.name)} logo={a.theme?.logo} sign={a.theme?.design?.sign} size={32} /></span>
                    <span className="sw-tx"><b>{tx(a.name)}{a.work > 0 && <i className="sw-n" title={t("Waits for you")}>{a.work}</i>}</b>{a.description && <span>{a.description}</span>}</span>
                  </a>
                ))}
                <div className="sw-h">{t("Workspaces")}</div>
                {mine.map((w) => (
                  <a key={w.key} href={withTenant(homeOf(w))} role="menuitem" className={!withApp && w.key === ws.key ? "on" : ""}>
                    <b>{t(w.key === "workspace" && apps.length ? "All work" : w.name)}</b><span>{t(w.who)}</span>
                  </a>
                ))}
              </div>
            )}
          </div>}
          <Me name={s.name} org={theme.org} />
        </div>
      </header>
      {nav && <div className="side-bg" onClick={() => setNav(false)} />}
      {(!inApp || nav) && (
        <aside id="side" className={"side" + (nav ? " open" : "") + (inApp ? " side-app" : "")}>
          {withApp ? <Link href="/home" className="side-brand">{brand}</Link>
            : <div className="side-t"><b>{t(ws.name)}</b>{others && <button type="button" className="side-sw" aria-label={t("Change app or workspace")} title={t("Change app or workspace")} onClick={() => setOpen(true)}><Icon name="swap" size={18} /></button>}</div>}
          {withApp && app && <Suspense><AppMenuNav app={app} /></Suspense>}
          {withApp && app?.mayEdit && !app.preview && <a className="side-a side-edit" href={withTenant(`/designer/apps/${app.key}`)}><span>{t("Change this app")}</span></a>}
          {withApp && !app?.preview && apps.filter((a) => a.key === appKey()).map((a) => <Fragment key={a.key}>
            {a.duties?.some((d) => ["owner", "auditor", "dpo"].includes(d)) && <a className="side-a" href={withTenant(`/admin/audit?app=${a.key}`)}><span>{t("Audit log")}</span></a>}
            {a.duties?.includes("dpo") && <a className="side-a" href={withTenant("/admin/privacy")}><span>{t("Personal data")}</span></a>}</Fragment>)}
          {!withApp && ws.items.filter(seen).map((i, n, all) => (<Fragment key={i.href}>
            {i.group && i.group !== all[n - 1]?.group && <div className="side-g">{t(i.group)}</div>}
            <Link href={i.href} className={"side-a" + (active(i) ? " on" : "")} aria-current={active(i) ? "page" : undefined}><i className="side-i"><Icon name={PICTURE[i.href] ?? "page"} /></i>
              <span>{t(i.label)}</span>
              {i.count && counts[i.count] ? <span className="side-n">{counts[i.count]}</span> : null}
            </Link></Fragment>
          ))}
          {(withApp || ws.key === "workspace") && <Shortcuts entries={entries} me={s.id} />}
          <div className="side-more">
            <YearSwitch app={app} className="side-year" />
            {mine.length + apps.length > 1 && <div className="side-h">{t("Go to")}</div>}
            {apps.filter((a) => a.key !== appKey()).map((a) => <a key={a.key} href={withTenant(`/a/${a.key}/home`)} className="side-a"><span>{tx(a.name)}</span></a>)}
            {mine.length + apps.length > 1 && mine.filter((w) => withApp || w.key !== ws.key).map((w) => <a key={w.key} href={withTenant(homeOf(w))} className="side-a"><span>{t(w.key === "workspace" && apps.length ? "All work" : w.name)}</span></a>)}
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
        {asRole && <div className="viewas">{t("Viewing as")} <b>{asRole}</b>, {t("read-only preview")} <button className="link" onClick={() => setViewAs("")}>{t("Stop")}</button></div>}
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
