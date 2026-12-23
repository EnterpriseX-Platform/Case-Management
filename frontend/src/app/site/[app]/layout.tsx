// The name and the words of the site in the page itself, for search engines
// and for a link shared with others; the pages are drawn in the browser.
import type { Metadata } from "next";
import { headers } from "next/headers";
import { SITE_HEADER, siteBase, siteTold } from "@/lib/siteaddr";
import type { Site } from "@/lib/sitemodel";

const th = (x: Site["tagline"]) => (!x ? "" : typeof x === "string" ? x : x.th || x.en || "");
export async function generateMetadata(): Promise<Metadata> {
  const at = siteTold((await headers()).get(SITE_HEADER));
  if (!at) return {};
  try {
    const r = await fetch(`${process.env.API_URL || "http://localhost:8080"}/api/public/site`, { headers: { "X-Tenant": at.tenant, "X-App": at.app }, next: { revalidate: 60 }, signal: AbortSignal.timeout(1500) });
    if (!r.ok) return { title: " ", robots: { index: false } };
    const s = (await r.json()) as Site, title = th(s.title), description = th(s.tagline) || undefined;
    // on two addresses the same page: search engines are told which one counts
    const canonical = s.domain && !at.own ? { alternates: { canonical: `https://${s.domain}/` } } : {};
    return { title, description, openGraph: { title, description, type: "website" }, ...(siteBase(at) && s.domain ? canonical : {}) };
  } catch { return {}; }
}
export default function SiteLayout({ children }: { children: React.ReactNode }) { return children; }
