"use client";
// UI shell: a workspace switcher in the header (Workspace, Operations,
// Studio, Admin) and one short side navigation per workspace. People only
// see the workspaces their roles open.
import { currentLang, setLang, t } from "@/lib/i18n";
import SubTabs from "./SubTabs";
import PublicShell from "./PublicShell";
import SignInAgain from "./SignInAgain";
import Dropdown from "./Dropdown";
import { appKey, herePath, setDraft, tenant, withTenant } from "@/lib/tenant";
import { NewsBar } from "./News";
import { Foot, NoticeBar } from "./Notice";
import { useNotice } from "@/lib/privacy";
import { useNews } from "@/lib/news";
import { AppView, menuHref, MyApp, tx, useApp } from "@/lib/app";
import Link from "@/components/TLink";
import { usePathname, useRouter } from "@/lib/nav";
import { Fragment, useEffect, useRef, useState } from "react";
import { api, Incident, Notification, Work, WORK_CHANGED } from "@/lib/api";
import { signOut } from "@/lib/oidc";
import { has, useSession } from "@/lib/useSession";
import { setInstall } from "@/lib/install";
import { applyAppTheme, applyTheme, effective, usePlainSize, useTheme } from "@/lib/theme";
import { setViewAs, useMyAccess, viewingAs } from "@/lib/access";
import type { Session } from "@/lib/api";

/** Pages anybody may read; the page about cookies too, for who is not signed in. */
const forAll = (path: string, s: Session | null | undefined) => /^\/public(\/|$)/.test(path) || (path === "/cookies" && s === null);

type Item = { href: string; label: string; count?: "work" | "incidents"; exact?: boolean; area?: string; roles?: string[]; group?: string; also?: string; /** also open to who has one of these duties in an app */ duties?: string[] };
type WS = { key: string; name: string; who: string; home: string; roles?: string[]; match: (p: string) => boolean; items: Item[] };

export const WORKSPACES: WS[] = [
  {
    key: "workspace", name: "Workspace", who: "Submit cases and do your work", home: "/home",
    match: (p) => /^\/(home|work|cases|news|profile|my-data|cookies|notifications|dashboards|explore|alerts)(\/|$)/.test(p) || p === "/",
    items: [
      { href: "/home", label: "Home" }, { href: "/work", label: "My work", count: "work" },
      { href: "/cases", label: "Cases" }, { href: "/news", label: "News" }, { href: "/dashboards", label: "Dashboards", area: "dashboards" },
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
      { href: "/designer/apps", label: "Apps" }, { href: "/studio", label: "Micro apps", exact: true }, { href: "/designer/forms", label: "Forms" }, { href: "/designer/screens", label: "Screens" }, { href: "/dashboards", label: "Dashboards", area: "dashboards" },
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
      { group: "Settings", href: "/admin/theme", label: "Theme" }, { group: "Settings", href: "/admin/mail", label: "E-mail", roles: ["cm:admin"] }, { group: "Settings", href: "/admin/calendar", label: "Business calendar" }, { group: "Settings", href: "/admin/files", label: "Files" },
      { group: "Settings", href: "/admin/security", label: "Sign-in security", roles: ["cm:admin"] },
      { group: "Data and other systems", href: "/admin/integrations", label: "Integrations" }, { group: "Data and other systems", href: "/admin/observability", label: "Data sources" },
      { group: "Data and other systems", href: "/admin/import", label: "Import" }, { group: "Data and other systems", href: "/admin/migration", label: "Version migration" },
      { group: "Records", href: "/admin/audit", label: "Audit log", roles: ["cm:admin", "cm:auditor"], duties: ["owner", "auditor", "dpo"] },
      { group: "Records", href: "/admin/evidence", label: "Evidence", roles: ["cm:admin", "cm:auditor"] },
      { group: "Records", href: "/admin/privacy", label: "Personal data", roles: ["cm:admin", "cm:auditor"], duties: ["dpo"] }, { group: "Records", href: "/admin/signins", label: "Sign-in log", roles: ["cm:admin", "cm:auditor"] },
    ],
  },
];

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
  return <Link href="/notifications" className="hdr-link">{t("Notifications")}{n ? ` (${n})` : ""}</Link>;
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
  return <div className="viewas">{t("Preview of the draft")} <b>{tx(app.name)}</b> · <span className="va-dd"><Dropdown placeholder="Seen as yourself" value={app.roles.length === 1 ? app.roles[0].key : undefined} options={(app.allRoles ?? []).map((r) => ({ value: r.key, label: `${t("seen as")} ${tx(r.name) || r.key}` }))}
      onChange={(v) => { setDraft({ app: app.key, as: v || undefined }); location.assign(withTenant(`/a/${app.key}/home`)); }} /></span> · {t("no case can be opened from here")}{" "}
    <button className="link" onClick={() => { const k = app.key; setDraft(null); location.assign(withTenant(`/designer/apps/${k}?tab=publish`)); }}>{t("Stop")}</button></div>;
}

export default function Shell({ children }: { children: React.ReactNode }) {
  const s = useSession();
  const theme = useTheme();
  const acc = useMyAccess();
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
    if (forAll(path, s)) return;
    if (tenant() && s === null && !path.startsWith("/login") && !path.startsWith("/signup") && !path.startsWith("/auth/")) router.replace(was.current || path === "/" || (path === "/home" && !appKey()) ? "/login" : `/login?next=${encodeURIComponent(herePath())}`);
  }, [s, path, router]);
  useEffect(() => {
    const h = (e: MouseEvent) => menuRef.current && !menuRef.current.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);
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
  const counts = useCounts(withApp ? "workspace" : ws.key, s?.id);
  useEffect(() => { // the look of the app on top of that of the organisation
    if (app) { applyAppTheme(theme, app.theme); document.title = tx(app.name); } else if (!withApp) applyTheme(effective(theme));
  }, [app, withApp, theme]);
  useEffect(() => {
    if (ready && tenant() && (app || !withApp)) setInstall(app?.key, app?.theme?.accent || theme.accent, app?.theme?.header || theme.header);
  }, [ready, app, withApp, theme, s?.id]);
  usePlainSize(/^\/(studio|designer|explore)\b/.test(path));
  const logo = theme.now?.theme.logo || app?.theme?.logo || theme.logo;

  // pages outside a tenant (the sign-in entry, the platform page) and the sign-in pages have no shell
  if (!ready) return null;
  if (!tenant() || path.startsWith("/login") || path.startsWith("/signup") || path.startsWith("/auth/")) return <>{children}</>;
  if (forAll(path, s)) return <PublicShell>{children}</PublicShell>;
  if (!s) return null;
  const byDuty = (i: Item) => !!i.duties && apps.some((a) => a.duties?.some((d) => i.duties!.includes(d)));
  // workspaces follow access policies once loaded (roles as a fallback)
  const areaOf: Record<string, string> = { operations: "operations", studio: "studio" };
  const mine = WORKSPACES.filter((w) => {
    if (asRole && w.key === "admin") return false;
    const area = areaOf[w.key];
    if (area && acc) return acc.areas[area] && acc.areas[area] !== "none";
    if (w.key === "admin" && w.items.some(byDuty)) return true;
    return allowed(w, s);
  });
  // inside an app the studio uses its own tabs and the full width
  const inApp = /^\/studio\/[^/]+\/[^/]+/.test(path) || /^\/designer\/forms\/[^/]+/.test(path) || /^\/work\/[^/]+/.test(path);
  const active = (i: Item) => (i.exact ? path === i.href : path === i.href || path === i.also || path.startsWith(i.href + "/"));

  return (
    <div className={"shell" + (inApp ? " shell-wide" : "")}>
      <SignInAgain />
      <a className="skip" href="#main">{t("Skip to content")}</a>
      <header className="hdr">
        <button className="hdr-menu" aria-label={t("Menu")} aria-expanded={nav} aria-controls="side" onClick={() => setNav(!nav)}><span aria-hidden>{nav ? "×" : "☰"}</span></button>
        <div className="sw-wrap" ref={menuRef}>
          <button className="switch" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} disabled={mine.length + apps.length < 2}>
            {mine.length + apps.length > 1 && <span className="sw-grid" aria-hidden>{Array.from({ length: 9 }, (_, i) => <i key={i} />)}</span>}
            {logo && <img className="hdr-logo" src={logo} alt="" />}
            {withApp ? <b className="sw-app">{tx(app?.name)}</b> : <>{theme.product || "Case Management"} <span className="sw-name">{t(ws.name)}</span></>}
          </button>
          {open && (
            <div className="sw-menu" role="menu">
              {apps.map((a) => (
                <a key={a.key} href={withTenant(`/a/${a.key}/home`)} role="menuitem" className={a.key === appKey() ? "on" : ""}>
                  <b>{tx(a.name)}{a.work > 0 && <i className="sw-n">{a.work}</i>}</b>{a.description && <span>{a.description}</span>}
                </a>
              ))}
              {apps.length > 0 && <hr />}
              {mine.map((w) => (
                <a key={w.key} href={withTenant(w.home)} role="menuitem" className={!withApp && w.key === ws.key ? "on" : ""}>
                  <b>{t(w.key === "workspace" && apps.length ? "All work" : w.name)}</b><span>{t(w.who)}</span>
                </a>
              ))}
            </div>
          )}
        </div>
        <div className="hdr-sp" />
        <form className="hdr-search" role="search" onSubmit={(e) => {
          e.preventDefault();
          const v = new FormData(e.currentTarget).get("q")?.toString().trim();
          if (v) router.push(`/search?q=${encodeURIComponent(v)}`);
        }}>
          <input name="q" type="search" placeholder={t("Search cases")} aria-label={t("Search cases")} />
        </form>
        <div className="hdr-user">
          <button onClick={() => setLang(currentLang() === "th" ? "en" : "th")} lang={currentLang() === "th" ? "en" : "th"}>{currentLang() === "th" ? "EN" : "ไทย"}</button>
          <Bell />
          <Link href="/profile" className="hdr-link">{s.name}</Link>
          <button onClick={() => signOut()}>{t("Sign out")}</button>
        </div>
      </header>
      {nav && <div className="side-bg" onClick={() => setNav(false)} />}
      {(!inApp || nav) && (
        <aside id="side" className={"side" + (nav ? " open" : "") + (inApp ? " side-app" : "")}>
          {!withApp && <div className="side-h">{t(ws.name)}</div>}
          {withApp && app?.menu.map((m, n, all) => {
            const href = menuHref(m), g = tx(m.group), out = m.kind === "link" && /^[a-z]+:/i.test(href);
            const on = m.kind === "new" ? path === "/cases/new" && location.search.includes(encodeURIComponent(m.ref ?? "")) : m.kind === "cases" ? path === "/cases" || (/^\/cases\//.test(path) && path !== "/cases/new") : path === href || path.startsWith(href + "/");
            return (<Fragment key={m.key}>
              {g && g !== tx(all[n - 1]?.group) && <div className="side-g">{g}</div>}
              {out ? <a className="side-a" href={href} target="_blank" rel="noopener noreferrer"><span>{tx(m.label)} ↗</span></a>
                : <Link href={href} className={"side-a" + (on ? " on" : "")} aria-current={on ? "page" : undefined}><span>{tx(m.label)}</span>{m.kind === "work" && counts.work ? <span className="side-n">{counts.work}</span> : null}</Link>}
            </Fragment>);
          })}
          {withApp && app?.mayEdit && !app.preview && <a className="side-a side-edit" href={withTenant(`/designer/apps/${app.key}`)}><span>{t("Change this app")}</span></a>}
          {withApp && !app?.preview && apps.filter((a) => a.key === appKey()).map((a) => <Fragment key={a.key}>
            {a.duties?.some((d) => ["owner", "auditor", "dpo"].includes(d)) && <a className="side-a" href={withTenant(`/admin/audit?app=${a.key}`)}><span>{t("Audit log")}</span></a>}
            {a.duties?.includes("dpo") && <a className="side-a" href={withTenant("/admin/privacy")}><span>{t("Personal data")}</span></a>}</Fragment>)}
          {!withApp && ws.items.filter((i) => {
            if (i.href === "/news" && !news?.items.length && !news?.mayWrite && !news?.mayApprove) return false;
            if (byDuty(i)) return true;
            if (ws.key === "admin" && !has(s, "cm:admin") && !has(s, "cm:supervisor")) return !!i.roles?.some((r) => has(s, r));
            if (i.roles && !i.roles.some((r) => has(s, r))) return false;
            if (i.area === "explore") return acc ? !!acc.explore : has(s, "cm:admin") || has(s, "cm:supervisor");
            return !i.area || !acc || (acc.areas[i.area] && acc.areas[i.area] !== "none");
          }).map((i, n, all) => (<Fragment key={i.href}>
            {i.group && i.group !== all[n - 1]?.group && <div className="side-g">{t(i.group)}</div>}
            <Link href={i.href} className={"side-a" + (active(i) ? " on" : "")}>
              <span>{t(i.label)}</span>
              {i.count && counts[i.count] ? <span className="side-n">{counts[i.count]}</span> : null}
            </Link></Fragment>
          ))}
          <div className="side-more">
            {mine.length + apps.length > 1 && <div className="side-h">{t("Go to")}</div>}
            {apps.filter((a) => a.key !== appKey()).map((a) => <a key={a.key} href={withTenant(`/a/${a.key}/home`)} className="side-a"><span>{tx(a.name)}</span></a>)}
            {mine.length + apps.length > 1 && mine.filter((w) => withApp || w.key !== ws.key).map((w) => <a key={w.key} href={withTenant(w.home)} className="side-a"><span>{t(w.key === "workspace" && apps.length ? "All work" : w.name)}</span></a>)}
            <div className="side-h">{s.name}</div>
            <button className="side-a" onClick={() => setLang(currentLang() === "th" ? "en" : "th")}><span>{currentLang() === "th" ? "English" : "ภาษาไทย"}</span></button>
            <Link href="/notifications" className="side-a"><span>{t("Notifications")}</span></Link>
            <Link href="/profile" className="side-a"><span>{t("Profile")}</span></Link>
            <button className="side-a" onClick={() => signOut()}><span>{t("Sign out")}</span></button>
          </div>
        </aside>
      )}
      <main className="main" id="main" tabIndex={-1}>
        {asRole && <div className="viewas">{t("Viewing as")} <b>{asRole}</b> · {t("read-only preview")} <button className="link" onClick={() => setViewAs("")}>{t("Stop")}</button></div>}
        {app?.preview && <DraftBar app={app} />}
        {app?.paused && !app.preview && <div className="viewas">{t("This app is closed: only those who look after it can see it.")}</div>}
        {!/^\/(news|studio|designer|admin)\b/.test(path) && <NewsBar l={news} />}
        {!/^\/(studio|designer|admin|my-data|cookies|(work|cases)\/.)/.test(path) && !app?.preview && <NoticeBar n={notice} set={setNotice} />}
        {!withApp && <SubTabs />}
        {withApp && !app ? appError && <div className="page"><div className="wq-empty"><h1>{t("You cannot open this app")}</h1><p>{t("Ask whoever looks after it to let you in.")}</p><a className="btn" href={withTenant("/home")}>{t("Go to my work")}</a></div></div> : children}
        {!inApp && !/^\/(studio|designer|admin)\b/.test(path) && (!withApp || app) && <Foot n={app?.preview ? null : notice} set={setNotice} />}
      </main>
    </div>
  );
}
