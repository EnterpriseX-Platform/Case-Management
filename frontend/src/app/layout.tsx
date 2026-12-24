import "./fonts.css";
import "./globals.css";
import "./forms.css";
import "./lists.css";
import "./start.css";
import "./dash.css";
import "./cases.css";
import "./flow.css";
import "./admin.css";
import "./report.css";
import "./frame.css";
import "./screens.css";
import "./site.css";
import "./blocks.css";
import "./modules.css";
import "./linked.css";
import "./runtime.css";
import "./look.css";
import { headers } from "next/headers";
import { connection } from "next/server";
import Parts from "@/components/Parts";
import Shell from "@/components/Shell";
import SiteShell from "@/components/site/SiteShell";
import { SITE_HEADER, siteTold } from "@/lib/siteaddr";

export const metadata = { title: "Case Management", description: "Low-code case management" };

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  await connection(); // every answer has its own nonce, so no page is made in advance
  const site = siteTold((await headers()).get(SITE_HEADER)); // a page of the site of an app has a frame of its own
  return (
    <html lang={site ? "th" : "en"} suppressHydrationWarning {...(site?.own ? { "data-site-tenant": site.tenant, "data-site-app": site.app, "data-site-also": site.also } : {})}>
      <body><Parts />{site ? <SiteShell>{children}</SiteShell> : <Shell>{children}</Shell>}</body>
    </html>
  );
}
