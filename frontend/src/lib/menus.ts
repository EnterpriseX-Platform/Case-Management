// The apps the platform itself is made of, and which of them a person has.
// One works in one app at a time: its few entries are the whole menu, the
// others are reached from the bar at the top (components/AppSwitch). Apps
// people make themselves (lib/app.ts) stand beside these in the same list.
import type { MyAccess } from "./api";

export type MenuItem = {
  href: string; label: string; count?: "work" | "incidents"; exact?: boolean; also?: string;
  area?: string; roles?: string[]; /** also open to who has one of these duties in an app */ duties?: string[];
  /** a page outside every organisation, for platform administrators */ platform?: boolean;
};
export type SystemApp = {
  key: string; name: string; who: string; icon: string; /** looked after, not worked in */ care?: boolean;
  roles?: string[]; /** the access policies decide, once they are read */ area?: string; /** more pages that belong to it */ more?: RegExp; items: MenuItem[];
};

/** At most six entries each: a longer list is not read any more. */
export const SYSTEM_APPS: SystemApp[] = [
  { key: "workspace", name: "Workspace", who: "Submit cases and do your work", icon: "house", items: [
    { href: "/home", label: "Home" }, { href: "/work", label: "My work", count: "work" }, { href: "/cases", label: "Cases" },
    { href: "/documents", label: "Documents" }, { href: "/calendar", label: "Calendar of activities" }, { href: "/news", label: "News" }] },
  { key: "reports", name: "Reports", who: "Dashboards, reports and figures", icon: "chart", items: [
    { href: "/dashboards", label: "Dashboards", area: "dashboards" }, { href: "/explore", label: "Explore", area: "explore" }, { href: "/alerts", label: "Alert rules", area: "explore" }] },
  { key: "operations", name: "Operations", who: "Follow up and manage the work", icon: "target", roles: ["cm:supervisor"], area: "operations", more: /^\/ops(\/|$)/, items: [
    { href: "/supervisor", label: "Overview" }, { href: "/ops/monitor", label: "Flow monitor" }, { href: "/ops/cases", label: "Cases" },
    { href: "/ops/queues", label: "Work queues", also: "/ops/rules" }, { href: "/incidents", label: "Incidents", count: "incidents" }] },
  { key: "studio", name: "Studio", who: "Build and publish apps", icon: "tool", care: true, roles: ["cm:designer", "cm:approver"], area: "studio", more: /^\/(studio|designer)(\/|$)/, items: [
    { href: "/designer/apps", label: "Apps" }, { href: "/studio", label: "Micro apps", exact: true }, { href: "/designer/forms", label: "Forms" },
    { href: "/designer/screens", label: "Screens" }, { href: "/admin/lists", label: "Lists of choices", roles: ["cm:designer"], area: "lists" }, { href: "/dashboards", label: "Dashboards", area: "dashboards" }] },
  { key: "people", name: "Users and rights", who: "People, roles and organisations", icon: "people", care: true, items: [
    { href: "/admin/users", label: "Users & queues" }, { href: "/admin/access", label: "Access" }, { href: "/admin/organizations", label: "Organisations", roles: ["cm:admin"] },
    { href: "/admin/org-users", label: "Organisation users", roles: ["cm:admin", "cm:orgadmin"] }, { href: "/admin/registrations", label: "Registrations", roles: ["cm:admin", "cm:orgadmin"] },
    { href: "/admin/visitors", label: "Accounts for visitors", roles: ["cm:admin"] }] },
  { key: "data", name: "Data and connections", who: "Other systems, lists and imports", icon: "coins", care: true, items: [
    { href: "/admin/integrations", label: "Integrations" }, { href: "/admin/sources", label: "Outside systems", roles: ["cm:admin"] }, { href: "/admin/observability", label: "Data sources" },
    { href: "/admin/lists", label: "Lists of choices", roles: ["cm:admin", "cm:designer"], area: "lists" }, { href: "/admin/import", label: "Import" }, { href: "/admin/migration", label: "Version migration" }] },
  { key: "settings", name: "Organisation settings", who: "Theme, mail, calendar and sign-in", icon: "gear", care: true, items: [
    { href: "/admin/theme", label: "Theme" }, { href: "/admin/mail", label: "E-mail", roles: ["cm:admin"] }, { href: "/admin/calendar", label: "Business calendar" },
    { href: "/admin/rounds", label: "Rounds for new cases", roles: ["cm:admin"], duties: ["owner"] }, { href: "/admin/clock", label: "Cases opened by the clock", roles: ["cm:admin"], duties: ["owner"] },
    { href: "/admin/security", label: "Sign-in security", roles: ["cm:admin"] }] },
  { key: "checks", name: "Checks", who: "What was done, and personal data", icon: "shield", care: true, items: [
    { href: "/admin/audit", label: "Audit log", roles: ["cm:admin", "cm:auditor"], duties: ["owner", "auditor", "dpo"] }, { href: "/admin/evidence", label: "Evidence", roles: ["cm:admin", "cm:auditor"] },
    { href: "/admin/privacy", label: "Personal data", roles: ["cm:admin", "cm:auditor"], duties: ["dpo"] }, { href: "/admin/signins", label: "Sign-in log", roles: ["cm:admin", "cm:auditor"] }, { href: "/admin/files", label: "Files", roles: ["cm:admin"] }] },
  { key: "platform", name: "Platform", who: "Organisations, servers and versions", icon: "layers", care: true, items: [
    { href: "/platform", label: "Organisations of the platform", platform: true, exact: true }, { href: "/platform/runtime", label: "Runtime (k3s/k8s)", platform: true },
    { href: "/admin/system", label: "State of the system", roles: ["cm:admin"] }] },
];

/** The picture beside an entry of the menu. */
export const PICTURE: Record<string, string> = {
  "/home": "house", "/work": "inbox", "/cases": "folder", "/documents": "page", "/calendar": "calendar", "/news": "news", "/dashboards": "chart", "/explore": "search", "/alerts": "bell",
  "/supervisor": "target", "/ops/monitor": "wave", "/ops/cases": "folder", "/ops/queues": "layers", "/incidents": "flag",
  "/designer/apps": "box", "/studio": "layers", "/designer/forms": "form", "/admin/lists": "list", "/designer/screens": "page",
  "/admin/users": "people", "/admin/access": "lock", "/admin/organizations": "building", "/admin/org-users": "people", "/admin/registrations": "plus", "/admin/visitors": "person", "/admin/theme": "sun", "/admin/mail": "mail",
  "/admin/calendar": "calendar", "/admin/rounds": "clock", "/admin/clock": "clock", "/admin/files": "folder", "/admin/security": "shield", "/admin/integrations": "link", "/admin/sources": "link", "/admin/observability": "wave", "/admin/import": "box", "/admin/migration": "layers",
  "/admin/audit": "book", "/admin/evidence": "check", "/admin/privacy": "person", "/admin/signins": "clock", "/admin/system": "wave", "/platform": "building", "/platform/runtime": "layers",
};

/** What decides which entries a person has. */
export type Wearer = {
  has: (role: string) => boolean; /** null: not read yet */ acc: Pick<MyAccess, "areas" | "explore"> | null;
  duties: string[]; /** there is news, or the person writes it */ news: boolean; platform: boolean; /** looking at the system as another role */ viewing: boolean;
};
const ADMIN = ["cm:admin", "cm:supervisor", "cm:orgadmin", "cm:auditor"];
const holds = (i: MenuItem, w: Wearer) => (i.area === "lists" && !!w.acc?.areas.lists) || !!i.duties?.some((d) => w.duties.includes(d)); // looks after a list, or has a duty in an app, whatever the role

export function sees(a: SystemApp, i: MenuItem, w: Wearer): boolean {
  if (i.platform) return w.platform;
  if (i.href === "/news") return w.news;
  if (holds(i, w)) return true;
  // administration: who is neither administrator nor supervisor sees only what names their role
  if (a.care && !a.area && !w.has("cm:admin") && !w.has("cm:supervisor")) return !!i.roles?.some(w.has);
  if (i.roles && !i.roles.some(w.has)) return false;
  if (i.area === "explore") return w.acc ? !!w.acc.explore : w.has("cm:admin") || w.has("cm:supervisor");
  return !i.area || i.area === "lists" || !w.acc || (!!w.acc.areas[i.area] && w.acc.areas[i.area] !== "none");
}
export const entriesOf = (a: SystemApp, w: Wearer) => a.items.filter((i) => sees(a, i, w));

/** Whether the person has the app at all; one without an entry is not shown. */
export function opensApp(a: SystemApp, w: Wearer): boolean {
  const l = entriesOf(a, w);
  if (!l.length) return false;
  if (a.area) return w.acc ? !!w.acc.areas[a.area] && w.acc.areas[a.area] !== "none" : !!a.roles?.some(w.has);
  if (!a.care) return true;
  return !w.viewing && (ADMIN.some(w.has) || l.some((i) => holds(i, w) && !(i.area === "lists" && w.has("cm:designer")))); // a designer has the lists in the studio
}

export const isAt = (i: MenuItem, path: string) => path === i.href || path === i.also || (!i.exact && path.startsWith(i.href + "/"));
const claims = (a: SystemApp, path: string) => !!a.more?.test(path) || a.items.some((i) => isAt(i, path));
/** Whether this app has the page; null: no app has it, as the profile. */
export const hasPage = (path: string, key?: string | null) => { const l = SYSTEM_APPS.filter((a) => claims(a, path)); return l.length ? l.some((a) => a.key === key) : null; };
/** Whether only one app has this page: then being there says which app one is in. */
export const only = (path: string) => SYSTEM_APPS.filter((a) => claims(a, path)).length === 1;

/** The app a page belongs to. A page of two apps, and one of none (the profile, the search), stays in the app one came from. */
export function appOf(path: string, mine: SystemApp[], came?: string | null): SystemApp {
  const has = SYSTEM_APPS.filter((a) => claims(a, path)), own = mine.filter((a) => has.includes(a)), last = mine.find((a) => a.key === came);
  if (!has.length) return last ?? SYSTEM_APPS[0];
  return own.find((a) => a === last) ?? own[0] ?? last ?? mine[0] ?? has[0]; // a page of an app one does not have: the menu stays
}
