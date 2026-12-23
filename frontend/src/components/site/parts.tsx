"use client";
// Small parts that the pages of a site share.
import { useEffect, useState } from "react";
import { SERVICE_ICONS, iconFor } from "@/components/blocks/icons";
import RoundLine from "@/components/RoundLine";
import Link from "@/components/TLink";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { setMyCode, type Offer } from "@/lib/public";
import { useSite } from "@/lib/site";
import { tx } from "@lowcode/core/text";
import { useTheme } from "@lowcode/look/theme";
import { plainText } from "@lowcode/ui/markup";

/** The name of the page in the tab of the browser: "Follow my request – Fund". */
export function useTitle(title?: string) {
  const { site } = useSite(), name = tx(site?.title), look = useTheme(); // the look brings the name of the system along
  useEffect(() => { if (name) document.title = title && title !== name ? `${title} – ${name}` : name; }, [title, name, look]);
}

/** A page of the site: its name, a sentence about it, the way back. */
export function SitePage({ title, intro, back, side, children, narrow, actions }: { title: string; intro?: React.ReactNode; back?: { href: string; label: string }; side?: React.ReactNode; children?: React.ReactNode; narrow?: boolean; actions?: React.ReactNode }) {
  useTitle(title);
  return <div className={"st-wrap st-page" + (narrow ? " st-narrow" : "")}>
    {back && <nav className="st-back" aria-label={t("Back")}><Link href={back.href}>{back.label}</Link></nav>}
    <header className="st-ph"><div><h1>{title}</h1>{intro && <div className="st-lead">{intro}</div>}</div>{actions && <div className="st-acts">{actions}</div>}</header>
    {side ? <div className="st-two"><div>{children}</div><aside className="st-side">{side}</aside></div> : children}
  </div>;
}

/** The drawing of a service, chosen by the words of its name. */
export function ServiceIcon({ title, size = 40 }: { title: string; size?: number }) {
  const x = SERVICE_ICONS[iconFor(title)];
  return <svg className="st-ic" width={size} height={size} viewBox="0 0 32 32" aria-hidden focusable="false">{x.f && <path className="f" d={x.f} />}<path className="l" d={x.d} /></svg>;
}

/** The first paragraph of a text, without its marks. */
export const firstLines = (s: string) => plainText(s.trim().split(/\n\s*\n/)[0] ?? "");

/** Services as rows: what it is, how long it takes, whether it is open now. */
export function ServiceRows({ services, wide }: { services: Offer[]; wide?: boolean }) {
  return <ul className={"st-svs" + (wide || services.length < 2 ? " one" : "")}>{services.map((o) => <li key={o.process}><Link href={`/s/${encodeURIComponent(o.process)}`}>
    <ServiceIcon title={tx(o.title)} />
    <span className="st-sv"><b>{tx(o.title)}</b>{tx(o.intro) && <span>{firstLines(tx(o.intro))}</span>}
      {(o.round || !!o.days) && <small>{!!o.days && <span>{t("Done within")} {o.days} {t("working days")}</span>}<RoundLine s={o.round} /></small>}</span></Link></li>)}</ul>;
}

/** The code of a request: typed with or without its lines. */
export const cleanCode = (x: string) => { const c = x.toUpperCase().replace(/[^0-9A-Z]/g, "").slice(0, 12); return c.length > 4 ? c.replace(/(.{4})(?=.)/g, "$1-") : c; };

/** The box for the code one got when sending; leads to the request. */
export function CodeBox({ onCode, busy, label = "Code you got when you sent it", go = "Open" }: { onCode?: (code: string) => void; busy?: boolean; label?: string; go?: string }) {
  const r = useRouter(), [code, setCode] = useState("");
  // an empty box is told by the browser at the box itself
  return <form className="st-code" onSubmit={(x) => { x.preventDefault(); if (!code.trim()) return; if (onCode) onCode(code); else { setMyCode(code); r.push("/track"); } }}>
    <label><span>{t(label)}</span><input className="mono" required autoComplete="off" autoCapitalize="characters" spellCheck={false} placeholder="XXXX-XXXX-XXXX" value={code} onChange={(x) => setCode(cleanCode(x.target.value))} /></label>
    <button className="btn" disabled={busy}>{t(go)}</button></form>;
}

/** Nothing here: what the place is for, and what to do. */
export const Nothing = ({ title, children }: { title: string; children?: React.ReactNode }) => <div className="st-none"><b>{title}</b>{children}</div>;

/** A page that is not there (any more). */
export function Gone({ title = "There is no such page", children }: { title?: string; children?: React.ReactNode }) {
  return <SitePage title={t(title)} intro={children ?? t("It may have moved, or the address is not quite right.")} narrow><div className="st-acts"><Link className="btn" href="/">{t("Go to the first page")}</Link></div></SitePage>;
}
