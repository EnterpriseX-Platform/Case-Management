"use client";
// Which app one is in, in the bar at the top; it opens the list of all one
// has. The menu at the side is that of this app alone.
import { Fragment, useEffect, useId, useRef, useState } from "react";
import AppSign from "@/components/AppSign";
import Icon from "@lowcode/ui/Icon";
import { isHex, onColor } from "@lowcode/core/colour";
import { tx, type MyApp } from "@/lib/app";
import { keyOf } from "@/lib/href";
import { t } from "@/lib/i18n";
import type { MenuItem, SystemApp } from "@/lib/menus";
import { withTenant } from "@/lib/tenant";
import { into } from "@/lib/useMenus";

/** The address of an entry of the platform's own apps, also from inside an app and from outside every organisation. */
export const hrefOf = (i: MenuItem) => (i.platform ? i.href : withTenant(i.href));
const MANY = 12; // from here on one looks for a name

type P = { name: string; /** the name where there is little room */ short?: string; sign?: React.ReactNode; here: string; apps: MyApp[]; mine: SystemApp[]; first: (a: SystemApp) => MenuItem | undefined; accent?: string };
export default function AppSwitch({ name, short, sign, here, apps, mine, first, accent }: P) {
  const [open, setOpen] = useState(false), [q, setQ] = useState(""), id = useId();
  const box = useRef<HTMLDivElement>(null), btn = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (e: Event) => { if (!box.current?.contains(e.target as Node)) setOpen(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") { setOpen(false); btn.current?.focus(); } };
    document.addEventListener("mousedown", away); document.addEventListener("focusin", away); document.addEventListener("keydown", esc);
    return () => { document.removeEventListener("mousedown", away); document.removeEventListener("focusin", away); document.removeEventListener("keydown", esc); };
  }, [open]);
  const label = <span className="as-n">{short ? <><b className="as-l">{name}</b><b className="as-sh">{short}</b></> : <><small>{t("App")}</small><b>{name}</b></>}</span>;
  if (apps.length + mine.length < 2) return <div className="as"><span className="as-b as-one">{sign}{label}</span></div>;
  const paint = (own?: string) => { const c = isHex(own) ? own! : accent; return { ["--cds-interactive" as string]: c, ...(isHex(c) ? { ["--cds-text-on-color" as string]: onColor(c!) } : {}) }; };
  const made = apps.map((a) => ({ key: `/${keyOf("app", a.key)}`, name: tx(a.name), who: a.description, n: a.work, href: withTenant(`/a/${a.id || a.key}/home`),
    sign: <span className="as-s" style={paint(a.theme?.accent)}><AppSign name={tx(a.name)} logo={a.theme?.logo} sign={a.theme?.design?.sign} size={32} /></span> }));
  const to = (a: SystemApp) => { const i = first(a); return i?.platform ? i.href : into(i ? hrefOf(i) : withTenant("/home"), a.key); };
  const own = (care: boolean) => mine.filter((a) => !!a.care === care).map((a) => ({ key: a.key, name: t(a.name), who: t(a.who), n: 0, href: to(a), sign: <span className="as-s as-own"><Icon name={a.icon} /></span> }));
  const want = q.trim().toLowerCase();
  const sets = [{ h: "To work in", l: [...own(false).slice(0, 1), ...made, ...own(false).slice(1)] }, { h: "To build and look after", l: own(true) }]
    .map((x) => ({ ...x, l: x.l.filter((a) => !want || `${a.name} ${a.who ?? ""}`.toLowerCase().includes(want)) })).filter((x) => x.l.length);
  return <div className="as" ref={box}>
    <button ref={btn} type="button" className="as-b" aria-expanded={open} aria-controls={id} aria-label={`${t("App")}: ${name}. ${t("Change app")}`} title={t("Change app")} onClick={() => { setQ(""); setOpen(!open); }}>{sign}{label}<i className="as-c" aria-hidden /></button>
    {/* loaded anew: another app has its own look and its own session of counts */}
    {open && <nav className="as-pop" id={id} aria-label={t("Apps")}>
      {apps.length + mine.length > MANY && <input type="search" autoFocus value={q} placeholder={t("Find an app")} aria-label={t("Find an app")} onChange={(e) => setQ(e.target.value)} />}
      {sets.map((x) => <Fragment key={x.h}><h2>{t(x.h)}</h2><ul>{x.l.map((a) => <li key={a.key}>
        <a href={a.href} data-anew aria-current={a.key === here ? "true" : undefined}>{a.sign}<span><b>{a.name}</b>{a.who && <small>{a.who}</small>}</span>{a.n > 0 && <i className="as-w" title={t("Waits for you")}>{a.n}</i>}</a></li>)}</ul></Fragment>)}
      {!sets.length && <p className="muted small">{t("No app has this name.")}</p>}
    </nav>}
  </div>;
}
