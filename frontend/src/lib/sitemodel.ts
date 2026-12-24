// The site of an app as data: what a builder sets, what a visitor gets, and
// what follows from both. Nothing here asks the server (that is site.ts).
import type { Screen } from "./api.ts";
import type { AppContent } from "./app.ts";
import { toIds, type IdTable } from "./href.ts";
import type { NewsItem } from "./news.ts";
import type { Offer, PublicCase } from "./public.ts";
import { locale, t } from "@lowcode/core/i18n";
import { stageLabel } from "@lowcode/core/tones";
import { part, tx, type Text } from "@lowcode/core/text";
import type { Theme } from "@lowcode/look/theme";

// ---- what a builder sets: AppContent.site
export type SiteMenu = { label: Text; kind: "home" | "page" | "services" | "service" | "track" | "news" | "data" | "link"; /** page: its key; service: the case type; link: the address */ to?: string };
export type SiteAccounts = "none" | "offered" | "needed";
export type SiteContact = { address?: Text; phone?: string; email?: string; hours?: Text };
export type SiteSettings = {
  on: boolean; title: Text; tagline?: Text; /** key of a page (portal screen); empty: made from the services */ home?: string;
  pages?: { key: string; title: Text }[]; /** empty: made from what the site has */ menu?: SiteMenu[]; accounts: SiteAccounts;
  contact?: SiteContact; /** at the foot */ links?: { label: Text; url: string }[]; /** the link "for officials" */ staff?: boolean; /** what differs from the look of the app */ theme?: Theme;
};

// ---- GET /api/public/site (X-Tenant, X-App): 404 while it is off or the app is not published
export type Site = {
  app: string; /** missing from an older server, as the ids below */ appId?: string; /** of what the site shows: all that a visitor's addresses can hold */ ids?: IdTable;
  title: Text; tagline?: Text; theme?: Theme; home: Screen | null; pages: { key: string; id?: string; title: Text }[]; menu: SiteMenu[];
  accounts: SiteAccounts; contact?: SiteContact; links?: { label: Text; url: string }[]; staff?: boolean;
  services: Offer[]; /** the newest six */ news: NewsItem[]; /** there is a privacy notice */ notice: boolean; /** there is open data */ data: boolean;
  /** the bound domain, which is then the address to name: "fund.go.th" */ domain?: string;
  /** the organisation */ org?: string; /** false: this place sends no e-mail, so nobody can make an account now */ signUp?: boolean;
};

/** One request of the person who is signed in. */
export type SiteRequest = { id: string; appId?: string; processId?: string; number: string; service: Text; title: Text; status: string; /** the stage it is at, in words */ stage?: string; stageEn?: string; /** something waits for the person */ todo: boolean; updatedAt: string };

// ---- pure: what the menu holds, which entry is lit
/** Where an entry leads, as an address of the site. */
export function siteMenuHref(m: SiteMenu): string {
  const to = encodeURIComponent(m.to ?? "");
  switch (m.kind) {
    case "page": return `/p/${to}`;
    case "services": return "/services";
    case "service": return `/s/${to}`;
    case "track": return "/track";
    case "news": return "/news";
    case "data": return "/data";
    case "link": return m.to ?? "/";
    default: return "/";
  }
}
export const MENU_WORDS: Record<SiteMenu["kind"], { th: string; en: string }> = {
  home: { th: "หน้าแรก", en: "Home" }, page: { th: "", en: "" }, services: { th: "บริการ", en: "Services" }, service: { th: "", en: "" }, track: { th: "ติดตามคำขอ", en: "Follow a request" },
  news: { th: "ข่าวประชาสัมพันธ์", en: "News" }, data: { th: "ข้อมูลเปิด", en: "Open data" }, link: { th: "", en: "" },
};
/** The menu as the builder made it, else one made from what the site has. */
export function siteMenu(s: Pick<Site, "menu" | "pages" | "services" | "news" | "data">): SiteMenu[] {
  const named = (m: SiteMenu): SiteMenu => (part(m.label, "th") || part(m.label, "en") ? m : { ...m, label: m.kind === "page" ? s.pages.find((p) => p.key === m.to)?.title ?? "" : m.kind === "service" ? s.services.find((o) => o.process === m.to)?.title ?? "" : MENU_WORDS[m.kind] });
  if (s.menu?.length) return s.menu.map(named).filter((m) => tx(m.label) && (m.kind !== "link" || !!m.to));
  const add = (kind: SiteMenu["kind"], on: boolean) => (on ? [{ kind, label: MENU_WORDS[kind] }] : []);
  return [...add("home", true), ...add("services", s.services.length > 0), ...add("track", s.services.length > 0), ...(s.pages ?? []).map((p): SiteMenu => ({ kind: "page", to: p.key, label: p.title })), ...add("news", s.news.length > 0), ...add("data", !!s.data)];
}
/** The service an address asks for, by its id or by its name. */
export const offerOf = (all: Offer[] | undefined, ref: string): Offer | undefined => all?.find((o) => o.process === ref) ?? all?.find((o) => o.processId === ref);

/** Which entry of the menu a page belongs to: at most one, the closest; -1 for none. Either name of a thing counts. */
export function siteMenuAt(menu: SiteMenu[], path: string): number {
  const here = toIds(path.replace(/[?#].*$/, "").replace(/(.)\/$/, "$1"));
  let best = -1, long = -1;
  menu.forEach((m, i) => {
    const h = toIds(siteMenuHref(m)), own = h === here || (h !== "/" && here.startsWith(h + "/")) || (m.kind === "services" && here.startsWith("/s/"));
    const n = m.kind === "services" && here.startsWith("/s/") ? 1 : h.length;
    if (m.kind !== "link" && own && n > long) { best = i; long = n; }
  });
  return best;
}

/** The site as a draft shows it, for the preview in the designer. */
export function siteOfDraft(app: string, c: AppContent, screens: Screen[], nameOf: (process: string) => string, news: NewsItem[] = []): { site: Site; pages: Record<string, Screen> } {
  const s: SiteSettings = c.site ?? newSite(c), of = (key?: string) => screens.find((x) => x.key === key && x.kind === "portal");
  const services = (c.parts ?? []).filter((p) => p.public).map((p): Offer => ({ app, process: p.process, title: tx(p.public!.title) ? p.public!.title : nameOf(p.process), intro: p.public!.intro, days: p.public!.days, appName: c.name }));
  const pages = (s.pages ?? []).filter((p) => of(p.key));
  return {
    site: { app, title: tx(s.title) ? s.title : c.name, tagline: s.tagline, theme: { ...c.theme, ...s.theme, design: { ...c.theme?.design, ...s.theme?.design } }, home: of(s.home) ?? null, pages, menu: s.menu ?? [], accounts: s.accounts, contact: s.contact, links: s.links, staff: s.staff,
      services, news: news.slice(0, 6), notice: !!(c.notice && (tx(c.notice.body) || c.notice.url)), data: !!c.datasets?.some((d) => d.open) },
    pages: Object.fromEntries(pages.map((p) => [p.key, of(p.key)!])),
  };
}
/** What a site starts with. */
export const newSite = (c: Pick<AppContent, "name" | "description">): SiteSettings => ({ on: false, title: c.name, tagline: c.description || undefined, accounts: "offered", staff: true });

/** What a service asks people to have ready: the files of its form, the needed ones first. */
export function toBring(schema?: { fields?: { key: string; type: string; label?: string; required?: boolean }[] } | null): { label: string; need: boolean }[] {
  const seen = new Set<string>();
  return (schema?.fields ?? []).filter((f) => f.type === "file" && f.label && !seen.has(f.label) && seen.add(f.label)).map((f) => ({ label: f.label!, need: !!f.required })).sort((a, b) => Number(b.need) - Number(a.need));
}

/** Requests in the order a person cares for: what waits for them, what runs, what is over. */
export function sortRequests(rs: SiteRequest[]): { todo: SiteRequest[]; running: SiteRequest[]; over: SiteRequest[] } {
  const by = [...rs].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt)), over = (r: SiteRequest) => r.status !== "running" && r.status !== "incident";
  return { todo: by.filter((r) => r.todo && !over(r)), running: by.filter((r) => !r.todo && !over(r)), over: by.filter(over) };
}

const date = (s: string) => new Date(s).toLocaleDateString(locale(), { dateStyle: "medium" });
/** Where a request stands, in a sentence for who sent it. todo: it waits for them; stop: it ended without an answer. */
export function standing(c: Pick<PublicCase, "steps" | "stages" | "status" | "due" | "closed">, now = Date.now()): { tone: "todo" | "running" | "over" | "stop"; head: string; more?: string } {
  if (c.status === "cancelled" || c.status === "failed") return { tone: "stop", head: t("This request was stopped"), more: c.closed ? date(c.closed) : undefined };
  if (c.closed || c.status === "completed") return { tone: "over", head: t("This request is finished"), more: c.closed ? date(c.closed) : undefined };
  if (c.steps.length) return { tone: "todo", head: t("The office waits for you"), more: c.steps.map((s) => s.name).join(", ") };
  const at = c.stages?.find((s) => s.state === "current"), late = !!c.due && Date.parse(c.due) < now;
  return { tone: "running", head: at ? `${t("It is at this stage")}: ${stageLabel(at)}` : t("The office is working on it"), more: late ? t("It takes longer than was promised. The office is still working on it.") : c.due ? `${t("You get an answer by")} ${date(c.due)}` : t("You need not do anything now.") };
}
