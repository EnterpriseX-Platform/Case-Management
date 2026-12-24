// Working on the draft of an app: what the checks say, what adding a micro app
// brings along, and what differs from the release people use now.
import type { AppContent, AppMenu, AppPart, AppRule } from "./app";
import { part, tx, withPart } from "@lowcode/core/text";
import { t } from "./i18n.ts";
import { rolesIn } from "./linked.ts";

export type Check = { level: "error" | "warning"; code: string; args?: Record<string, string>; tab?: string };
export type Release = {
  app: string; no: number; status: "requested" | "live" | "replaced" | "refused"; note?: string; content: AppContent; checks?: Check[];
  requestedBy: string; requestedAt: string; decidedBy?: string; decidedAt?: string; reason?: string; solo?: boolean;
};
export type Member = { user: string; roles?: string[]; /** when it ends by itself */ until?: string };
export type Access = { everyone?: boolean; roles?: string[]; members?: Member[] };
export type Duty = { user: string; duty: string };
export type AppDetail = {
  /** missing from an older server */ id?: string; key: string; status: "draft" | "live" | "paused"; live?: number; last?: number; draft: AppContent; access: Access; team?: Duty[]; rev: number;
  updatedAt: string; releases: Release[]; checks: Check[]; liveNow?: AppContent; outside?: Record<string, number>;
  review?: { by: string; at: string }; mayEdit: boolean; mayOwn: boolean; mayDecide: boolean; solo: boolean;
};
export type Needs = { roles: string[]; children: string[]; noPublic?: string; lines?: { key: string; label: string }[] | null };

const CHECKS: Record<string, string> = {
  "pick-empty": "{part}: rule {no} for the version has no condition",
  "pick-question": "{part}: choose the questions the rules for the version look at",
  "pick-public": "{part}: on the web only the rules by year choose the version, the other answers are not known yet",
  "pick-unasked": "{part}: version {no} does not ask “{field}” on its first form, so the answer is not shown there",
  "no-parts": "Choose at least one micro app",
  "part-missing": "{part}: the chosen version is gone, choose another",
  "part-unpublished": "{part}: version {no} is published together with the app",
  "part-archived": "{part}: version {no} is archived, choose another",
  "part-broken": "{part}: version {no} cannot run yet ({why})",
  "part-old": "{part}: a newer version than {no} is published",
  "role-missing": "{part} needs the role “{role}”: add it",
  "role-dropped": "The role “{role}” is left out while cases are running: whoever has it now keeps it for those cases",
  "part-dropped": "“{part}” is left out while its cases are running: they stay with the people who have them now",
  "prefix-taken": "{part} and {other} both start their case numbers with {prefix}",
  "role-empty": "Nobody has the role “{role}” yet",
  "child-missing": "{part} opens cases of “{child}”: add that micro app too",
  "nobody-creates": "{part}: say who may open a case",
  "no-menu": "The menu is empty",
  "menu-unnamed": "Menu entry {entry} has no name",
  "menu-broken": "Menu or first page “{entry}” leads nowhere: choose what it opens",
  "data-broken": "The data set “{entry}” uses something that is not there any more: open it and choose again",
  "data-closed": "Open data “{entry}”: the column “{column}” holds personal or protected data",
  "page-dashboard": "Page “{page}” shows a dashboard that is not there any more: choose another",
  "page-list": "Page “{page}” shows a list that this app does not have: choose another",
  "menu-count": "Menu entry “{entry}” counts a list that is not there any more: choose another",
  "menu-nobody": "No role of the app sees the menu entry “{entry}”",
  "menu-cannot-create": "The people who see “{entry}” may not open such a case",
  "nobody-enters": "Say who may open the app",
  "role-outside": "People with the role “{role}” have a role in the app but may not open it",
  "no-purpose": "{part}: say what the personal data is used for: {fields}",
  "public-form": "{part} cannot be open to everyone: {why}",
  "no-notice": "Write the privacy notice of the app",
  "unfilled-notice": "The privacy notice still has a text to fill in: {text}",
  "unfilled-site": "The site still has a text to fill in: {text}",
  "unfilled-page": "Page “{page}” still has a text to fill in: {text}",
  "site-untitled": "Give the site a name",
  "site-page": "A page of the site, “{page}”, is not there any more: choose another",
  "site-block": "Page “{page}” holds parts that only people of the organisation see: they are left out on the site",
  "site-page-untitled": "Give the page “{page}” of the site a title",
  "site-menu": "The site menu entry “{entry}” leads nowhere: choose what it opens",
  "site-empty": "The site shows nothing yet: choose a first page or open a service to everyone",
  "site-accounts": "Accounts on the site need e-mail and sign-in with a password, which are not set up here",
  "need-unmatched": "{need}: choose the system it stands for here",
  "need-closed": "{table}: the system is off, or not open to this app for this",
  "linked-shape": "{table}: “{column}” is not there any more, or of another type",
  "linked-no-key": "{table}: without a sure key it can only be listed",
  "linked-no-rows": "{table}: say who sees which rows; {role} has none",
  "linked-rows-weak": "{table}: this API cannot keep to the rule for rows",
  "linked-no-open": "{table}: to change or remove, it must be possible to open one record",
  "linked-no-param": "{table}: this API has no parameter for “{column}”",
  "op-column-needed": "{op}: the other system insists on “{column}”",
  "op-closed": "{op}: “{column}” may not be used",
  "page-op": "Page “{page}”: the action {op} is not there",
  "page-op-kind": "Page “{page}”: {op} cannot stand in this place",
  "page-op-site": "Page “{page}” of the public site shows records of another system",
  "op-nobody": "{op}: no role may do this",
  "op-waits": "{op} will wait until a second person approves it",
  "linked-weak": "{table}: a change at the very same moment may not be noticed",
  "linked-stale": "{table}: the other system could not be asked; this is from {date}",
  "linked-open-signup": "People choose their own unit when they register: their choice does not count for rows",
};
/** A finding of the check in words. */
export const checkText = (c: Check) => (CHECKS[c.code] ? t(CHECKS[c.code]) : c.code).replace(/\{(\w+)\}/g, (_, k) => k === "why" ? (c.args?.why ?? "").split(": ").map((y, i) => (i ? y : t(y))).join(": ") : c.args?.[k] ?? "");

/** The menu entry that opens a case of a part. */
export const newEntry = (process: string, name: string): AppMenu => ({ key: `new-${process}`, label: { th: `สร้าง${name}`, en: `New: ${name}` }, kind: "new", ref: process });

/** Adds a micro app with the roles its flow asks for. */
export function addPart(c: AppContent, p: AppPart, name: string, needs: Needs): AppContent {
  if ((c.parts ?? []).some((x) => x.process === p.process)) return c;
  const roles = [...(c.roles ?? [])];
  for (const r of needs.roles) if (!roles.some((x) => x.key === r)) roles.push({ key: r, name: r });
  const isChild = p.rules === undefined; // opened by another part: nobody starts it from the menu
  // files are what a decision rests on: nobody deletes them until the app says so
  const rules: AppRule[] = p.rules?.length ? p.rules : [{ role: "*", without: ["delete"] }];
  return { ...c, roles, parts: [...(c.parts ?? []), { ...p, rules }], menu: isChild ? c.menu : [newEntry(p.process, name), ...(c.menu ?? [])] };
}

/** Takes a micro app out, with what only it needed. */
export function removePart(c: AppContent, process: string, left: Needs[]): AppContent {
  const needed = new Set([...left.flatMap((n) => n.roles), ...(c.linked ?? []).flatMap(rolesIn)]);
  const gone = new Set((c.roles ?? []).filter((r) => !needed.has(r.key) && !r.roles?.length).map((r) => r.key));
  const drop = (rs?: string[]) => rs?.filter((r) => !gone.has(r));
  return {
    ...c, roles: (c.roles ?? []).filter((r) => !gone.has(r.key)),
    parts: (c.parts ?? []).filter((p) => p.process !== process).map((p) => ({ ...p, rules: p.rules?.filter((r) => !gone.has(r.role)) })),
    menu: (c.menu ?? []).filter((m) => !(m.kind === "new" && m.ref === process)).map((m) => ({ ...m, roles: drop(m.roles) })),
    homes: c.homes?.map((h) => ({ ...h, roles: drop(h.roles) })),
  };
}

/** Changes what one role may do with a micro app; a rule that gives nothing goes. */
export function setRule(p: AppPart, role: string, change: Partial<AppRule>): AppPart {
  const every = p.rules?.find((r) => r.role === "*")?.without;
  // a first rule of a role starts with what everybody in the app may not do
  const old = p.rules?.find((r) => r.role === role) ?? { role, ...(every?.length ? { without: every } : {}) };
  const n: AppRule = { ...old, ...change };
  if (n.manage && !n.see) n.see = "all";
  const rest = (p.rules ?? []).filter((r) => r.role !== role);
  return { ...p, rules: n.create || n.see || n.manage || n.without?.length || "without" in change ? [...rest, n] : rest };
}

/** The same role under another key-free name. */
export const rename = (c: AppContent, key: string, l: "th" | "en", v: string): AppContent => ({ ...c, roles: c.roles?.map((r) => (r.key === key ? { ...r, name: withPart(r.name, l, v) } : r)) });

export function move<T>(xs: T[], i: number, by: number): T[] {
  const j = i + by;
  if (j < 0 || j >= xs.length) return xs;
  const n = [...xs];
  [n[i], n[j]] = [n[j], n[i]];
  return n;
}

const same = (a: unknown, b: unknown) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);

/** What changes for people when the draft is published, in words. */
export function changes(from: AppContent | undefined, to: AppContent, nameOf: (process: string) => string): string[] {
  if (!from) return [];
  const out: string[] = [];
  const both = <T,>(a: T[] = [], b: T[] = [], key: (x: T) => string, label: (x: T) => string, what: string, diff?: (x: T, y: T) => string | undefined) => {
    for (const x of a) if (!b.some((y) => key(y) === key(x))) out.push(`${t(what)} “${label(x)}”: ${t("removed")}`);
    for (const y of b) {
      const x = a.find((z) => key(z) === key(y));
      if (!x) out.push(`${t(what)} “${label(y)}”: ${t("added")}`);
      else { const d = diff ? diff(x, y) : same(x, y) ? undefined : t("changed"); if (d) out.push(`${t(what)} “${label(y)}”: ${d}`); }
    }
  };
  if (!same(from.name, to.name)) out.push(`${t("Name of the app")}: ${tx(from.name)} → ${tx(to.name)}`);
  both(from.parts, to.parts, (p) => p.process, (p) => nameOf(p.process), "Micro app", (x, y) => {
    const d = [x.versionId !== y.versionId && `${t("version")} ${x.versionNo} → ${y.versionNo}`, !same(x.rules, y.rules) && t("who may do what changed"), (x.prefix ?? "") !== (y.prefix ?? "") && t("case number prefix changed"), !same(x.pick, y.pick) && t("the rules for the version changed")].filter(Boolean);
    return d.length ? d.join(", ") : undefined;
  });
  both(from.roles, to.roles, (r) => r.key, (r) => tx(r.name) || r.key, "Role");
  both(from.menu, to.menu, (m) => m.key, (m) => tx(m.label), "Menu");
  const order = (m?: AppMenu[]) => (m ?? []).map((x) => x.key).filter((k) => (from.menu ?? []).some((y) => y.key === k) && (to.menu ?? []).some((y) => y.key === k));
  if (!same(order(from.menu), order(to.menu))) out.push(t("The menu is in another order"));
  // only an app that is published or waits for it carries its pages and dashboards
  if (from.screens && to.screens) both(from.screens, to.screens, (x) => x.key, (x) => x.name, "Page", (x, y) => (same([x.name, x.roles, x.layout], [y.name, y.roles, y.layout]) ? undefined : t("changed")));
  if (from.dashboards && to.dashboards) both(from.dashboards, to.dashboards, (x) => x.id ?? "", (x) => x.name, "Dashboard", (x, y) => (same([x.name, x.widgets, x.where, x.days, x.from, x.to], [y.name, y.widgets, y.where, y.days, y.from, y.to]) ? undefined : t("changed")));
  both(from.linked, to.linked, (x) => x.key, (x) => tx(x.name) || x.key, "Linked table", (x, y) => {
    const of = `${tx(y.name) || y.key}: `;
    both(x.columns ?? [], y.columns ?? [], (c) => c.key, (c) => of + (tx(c.label) || c.key), "Column");
    both(x.ops ?? [], y.ops ?? [], (o) => o.key, (o) => of + (tx(o.name) || o.key), "Action");
    return [!same([x.name, x.need, x.object, x.id, x.title], [y.name, y.need, y.object, y.id, y.title]) && t("changed"), !same(x.rows ?? [], y.rows ?? []) && t("who sees which rows changed")].filter(Boolean).join(", ") || undefined;
  });
  both(from.datasets, to.datasets, (x) => x.key, (x) => x.name, "Data set");
  both(from.lists, to.lists, (x) => x.id ?? "", (x) => x.name, "List of cases");
  if (!same(from.homes ?? [], to.homes ?? [])) out.push(t("First pages changed"));
  if (!same(from.notice, to.notice)) out.push(t("Privacy notice changed"));
  if (!same(from.theme, to.theme)) out.push(t("The look changed"));
  if ((from.description ?? "") !== (to.description ?? "")) out.push(t("Description changed"));
  return out;
}

export { part, tx, withPart };
