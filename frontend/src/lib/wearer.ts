// What an app gives to one of its pages while the page is made: its name, its
// look and its services.
import { tx } from "@lowcode/core/text";
import type { Theme } from "@lowcode/look/theme";
import type { AppContent } from "./app";
import type { SiteContact } from "./sitemodel";

type Service = { key: string; title: string; about?: string; href: string };
export type Wearer = { key: string; name: string; /** the page is for the public */ site: boolean; own: (Theme | undefined)[]; services: Service[]; contact?: SiteContact };

/** What an app gives to one of its pages. */
export function wearer(key: string, c: AppContent, page: string, names: Map<string, string>): Wearer {
  const site = c.site, open = !!site && (site.home === page || !!site.pages?.some((p) => p.key === page));
  const parts = (c.parts ?? []).filter((p) => !open || p.public);
  return { key, name: (open && tx(site!.title)) || tx(c.name), site: open, own: open ? [{ header: "#ffffff" }, c.theme, site!.theme] : [c.theme],
    services: parts.map((p) => ({ key: p.process, title: (open && tx(p.public?.title)) || names.get(p.process) || p.process, about: open ? tx(p.public?.intro).split(/\n\s*\n/)[0] : undefined, href: "#" })), contact: open ? site!.contact : undefined };
}
