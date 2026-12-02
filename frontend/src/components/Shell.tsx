"use client";
// UI shell: a workspace switcher in the header (Workspace, Operations,
// Studio, Admin) and one short side navigation per workspace. People only
// see the workspaces their roles open.
import { t } from "@/lib/i18n";
import { tenant } from "@/lib/tenant";
import Link from "@/components/TLink";
import { usePathname, useRouter } from "@/lib/nav";
import { useEffect, useRef, useState } from "react";
import { api, Incident, Notification, Work, WORK_CHANGED } from "@/lib/api";
import { signOut } from "@/lib/oidc";
import { has, useSession } from "@/lib/useSession";
import { useTheme } from "@/lib/theme";
import { setViewAs, useMyAccess, viewingAs } from "@/lib/access";
import type { Session } from "@/lib/api";

type Item = { href: string; label: string; count?: "work" | "incidents"; exact?: boolean; area?: string; roles?: string[] };
type WS = { key: string; name: string; who: string; home: string; roles?: string[]; match: (p: string) => boolean; items: Item[] };

export const WORKSPACES: WS[] = [
  {
    key: "workspace", name: "Workspace", who: "Submit cases and do your work", home: "/home",
    match: (p) => /^\/(home|work|cases|profile|notifications|dashboards|explore|alerts)(\/|$)/.test(p) || p === "/",
    items: [
      { href: "/home", label: "Home" }, { href: "/work", label: "My work", count: "work" },
      { href: "/cases", label: "Cases", exact: true }, { href: "/cases/new", label: "New case" }, { href: "/dashboards", label: "Dashboards", area: "dashboards", exact: true }, { href: "/dashboards/reports", label: "Reports", area: "dashboards" },
      { href: "/explore", label: "Explore", area: "explore" }, { href: "/alerts", label: "Alert rules", area: "explore" },
    ],
  },
  {
    key: "operations", name: "Operations", who: "Follow up and manage the work", home: "/supervisor", roles: ["cm:supervisor"],
    match: (p) => /^\/(supervisor|ops|incidents)(\/|$)/.test(p),
    items: [
      { href: "/supervisor", label: "Overview" }, { href: "/ops/monitor", label: "Flow monitor" }, { href: "/ops/cases", label: "Cases" },
      { href: "/ops/queues", label: "Work queues" }, { href: "/ops/rules", label: "Work distribution" },
      { href: "/incidents", label: "Incidents", count: "incidents" },
    ],
  },
  {
    key: "studio", name: "Studio", who: "Build and publish apps", home: "/studio", roles: ["cm:designer", "cm:approver"],
    match: (p) => /^\/(studio|designer)(\/|$)/.test(p),
    items: [
      { href: "/studio", label: "Apps", exact: true }, { href: "/designer/forms", label: "Forms" }, { href: "/designer/screens", label: "Screens" },
    ],
  },
  {
    key: "admin", name: "Admin", who: "Users, settings and data", home: "/admin/users", roles: ["cm:admin", "cm:supervisor", "cm:orgadmin"],
    match: (p) => /^\/admin(\/|$)/.test(p),
    items: [
      { href: "/admin/users", label: "Users & queues" }, { href: "/admin/access", label: "Access" }, { href: "/admin/calendar", label: "Business calendar" }, { href: "/admin/theme", label: "Theme" }, { href: "/admin/files", label: "Files" }, { href: "/admin/integrations", label: "Integrations" }, { href: "/admin/observability", label: "Data sources" },
      { href: "/admin/import", label: "Import" }, { href: "/admin/migration", label: "Version migration" }, { href: "/admin/audit", label: "Audit log" },
      { href: "/admin/organizations", label: "Organisations", roles: ["cm:admin"] },
      { href: "/admin/org-users", label: "Organisation users", roles: ["cm:admin", "cm:orgadmin"] },
      { href: "/admin/registrations", label: "Registrations", roles: ["cm:admin", "cm:orgadmin"] },
      { href: "/admin/security", label: "Sign-in security", roles: ["cm:admin"] },
      { href: "/admin/signins", label: "Sign-in log", roles: ["cm:admin"] },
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
    // "My work" counts what the My work list shows: items assigned to me
    const f = () => {
      if (ws === "workspace") api.get<Work[]>("/api/work").then((x) => setC({ work: (x ?? []).filter((w) => w.assignee === me).length })).catch(() => {});
      if (ws === "operations") api.get<Incident[]>("/api/incidents?status=open").then((x) => setC({ incidents: (x ?? []).length })).catch(() => {});
    };
    f();
    window.addEventListener(WORK_CHANGED, f);
    return () => window.removeEventListener(WORK_CHANGED, f);
  }, [ws, path, me]);
  return c;
}

export default function Shell({ children }: { children: React.ReactNode }) {
  const s = useSession();
  const theme = useTheme();
  const acc = useMyAccess();
  const asRole = typeof window !== "undefined" ? viewingAs() : "";
  const path = usePathname();
  const router = useRouter();
  const [open, setOpen] = useState(false);
  // the tenant is known only in the browser: render nothing until then, so the
  // server page and the first browser render match (no second copy left behind)
  const [ready, setReady] = useState(false);
  useEffect(() => setReady(true), []);
  const menuRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (tenant() && s === null && path !== "/login" && !path.startsWith("/signup") && !path.startsWith("/auth/")) router.replace("/login");
  }, [s, path, router]);
  useEffect(() => {
    const h = (e: MouseEvent) => menuRef.current && !menuRef.current.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", h);
    return () => document.removeEventListener("mousedown", h);
  }, []);
  useEffect(() => setOpen(false), [path]);
  const ws = WORKSPACES.find((w) => w.match(path)) ?? WORKSPACES[0];
  const counts = useCounts(ws.key, s?.id);

  // pages outside a tenant (the sign-in entry, the platform page) and the sign-in pages have no shell
  if (!ready) return null;
  if (!tenant() || path === "/login" || path.startsWith("/signup") || path.startsWith("/auth/")) return <>{children}</>;
  if (!s) return null;
  // workspaces follow access policies once loaded (roles as a fallback)
  const areaOf: Record<string, string> = { operations: "operations", studio: "studio" };
  const mine = WORKSPACES.filter((w) => {
    if (asRole && w.key === "admin") return false;
    const area = areaOf[w.key];
    if (area && acc) return acc.areas[area] && acc.areas[area] !== "none";
    return allowed(w, s);
  });
  // inside an app the studio uses its own tabs and the full width
  const inApp = /^\/studio\/[^/]+\/[^/]+/.test(path) || /^\/designer\/forms\/[^/]+/.test(path);
  const active = (i: Item) => (i.exact ? path === i.href : path === i.href || path.startsWith(i.href + "/"));

  return (
    <div className={"shell" + (inApp ? " shell-wide" : "")}>
      <header className="hdr">
        <div className="sw-wrap" ref={menuRef}>
          <button className="switch" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} disabled={mine.length < 2}>
            {mine.length > 1 && <span className="sw-grid" aria-hidden>{Array.from({ length: 9 }, (_, i) => <i key={i} />)}</span>}
            {theme.logo && <img className="hdr-logo" src={theme.logo} alt="" />}
            {theme.product || "Case Management"} <span className="sw-name">{t(ws.name)}</span>
          </button>
          {open && (
            <div className="sw-menu" role="menu">
              {mine.map((w) => (
                <Link key={w.key} href={w.home} role="menuitem" className={w.key === ws.key ? "on" : ""}>
                  <b>{t(w.name)}</b><span>{t(w.who)}</span>
                </Link>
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
          <Bell />
          <Link href="/profile" className="hdr-link">{s.name}</Link>
          <button onClick={() => signOut()}>{t("Sign out")}</button>
        </div>
      </header>
      {!inApp && (
        <aside className="side">
          <div className="side-h">{t(ws.name)}</div>
          {ws.items.filter((i) => {
            if (ws.key === "admin" && !has(s, "cm:admin") && !has(s, "cm:supervisor")) return !!i.roles?.includes("cm:orgadmin") && has(s, "cm:orgadmin");
            if (i.roles && !i.roles.some((r) => has(s, r))) return false;
            if (i.area === "explore") return acc ? !!acc.explore : has(s, "cm:admin") || has(s, "cm:supervisor");
            return !i.area || !acc || (acc.areas[i.area] && acc.areas[i.area] !== "none");
          }).map((i) => (
            <Link key={i.href} href={i.href} className={"side-a" + (active(i) ? " on" : "")}>
              <span>{t(i.label)}</span>
              {i.count && counts[i.count] ? <span className="side-n">{counts[i.count]}</span> : null}
            </Link>
          ))}
        </aside>
      )}
      <main className="main">
        {asRole && <div className="viewas">Viewing as <b>{asRole}</b> · read-only preview <button className="link" onClick={() => setViewAs("")}>Stop</button></div>}
        {children}
      </main>
    </div>
  );
}
