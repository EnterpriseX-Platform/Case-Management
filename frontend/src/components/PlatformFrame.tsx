"use client";
// Around the pages of the platform (/admin, /platform/runtime), which stand
// outside every organisation: the frame, and the door. For
// platform administrators, signed in to the home organisation.
import { useEffect, useState } from "react";
import IdleNotice from "@/components/IdleNotice";
import SignInAgain from "@/components/SignInAgain";
import { api, ApiError, getSession } from "@/lib/api";
import { t } from "@/lib/i18n";
import { isAt, PICTURE, SYSTEM_APPS } from "@/lib/menus";
import { setTenantOverride, withTenant } from "@/lib/tenant";
import { goInto, useMenus } from "@/lib/useMenus";
import { useSession } from "@/lib/useSession";
import AppSwitch, { hrefOf } from "@/components/AppSwitch";
import Icon from "@lowcode/ui/Icon";
import Mark from "@lowcode/ui/Mark";

/** The frame of the pages of the platform: the same bar and menu as inside an organisation. Only once the door is open. */
export function PlatformShell({ at, children, wide }: { at: string; children: React.ReactNode; wide?: boolean }) {
  const s = useSession(), { apps, mine, entries } = useMenus(s), [nav, setNav] = useState(false);
  const me = SYSTEM_APPS.find((a) => a.key === "platform")!;
  useEffect(() => { if (s) goInto(me.key); }, [s, me]);
  useEffect(() => { if (!nav) return; const h = (e: KeyboardEvent) => { if (e.key === "Escape") setNav(false); }; document.addEventListener("keydown", h); return () => document.removeEventListener("keydown", h); }, [nav]);
  return <div className="shell platform">
    <a className="skip" href="#main">{t("Skip to content")}</a>
    <header className="hdr">
      <button type="button" className="hdr-menu hdr-narrow" aria-label={t(nav ? "Put the menu away" : "Menu")} aria-expanded={nav} aria-controls="side" onClick={() => setNav(!nav)}><Icon name={nav ? "close" : "menu"} size={22} /></button>
      <a href={withTenant("/home")} className="hdr-brand" aria-label="Case Management"><Mark size={28} /><b>Case Management</b></a>
      <AppSwitch name={t(me.name)} here={me.key} apps={apps} mine={mine} first={(a) => entries(a)[0]} />
      <span className="hdr-sp" />{s && <span className="hdr-org">{s.name}</span>}
    </header>
    {nav && <div className="side-bg" onClick={() => setNav(false)} />}
    {/* loaded anew: the frame around the pages of an organisation must not come up here */}
    <aside id="side" className={"side" + (nav ? " open" : "")}><nav aria-label={t(me.name)}>{entries(me).map((i) => <a key={i.href} href={hrefOf(i)} data-anew className={"side-a" + (isAt(i, at) ? " on" : "")} aria-current={isAt(i, at) ? "page" : undefined}><i className="side-i"><Icon name={PICTURE[i.href] ?? "page"} /></i><span>{t(i.label)}</span></a>)}</nav></aside>
    <main className="main" id="main" tabIndex={-1}><div className={"platform-main" + (wide ? " ru-main" : "")}>{children}</div></main>
  </div>;
}

type Door = "wait" | "open" | "shut" | "away";
export default function PlatformFrame({ at, children }: { at: string; children: (home: string) => React.ReactNode }) {
  const [home, setHome] = useState(""), [door, setDoor] = useState<Door>("wait");
  useEffect(() => {
    let dead = false, timer: ReturnType<typeof setTimeout>;
    const knock = async () => {
      try {
        const r = await fetch("/api/auth/config");
        if (!r.ok) throw new Error(String(r.status));
        const c = await r.json();
        if (dead) return;
        setHome(c.tenant); setTenantOverride(c.tenant);
        const me = await api.get<{ platformAdmin: boolean }>("/api/platform/me");
        if (!dead) setDoor(me.platformAdmin ? "open" : "shut");
      } catch (x) {
        if (dead) return;
        const no = x instanceof ApiError && x.status >= 400 && x.status < 500;
        setDoor(no ? "shut" : "away");
        if (!no) timer = setTimeout(knock, 5000); // it is just being replaced, perhaps by this very page
      }
    };
    void knock();
    return () => { dead = true; clearTimeout(timer); };
  }, []);
  if (door === "open") return <><SignInAgain /><IdleNotice me={getSession()?.id} /><PlatformShell at={at} wide>{children(home)}</PlatformShell></>;
  return <div className="platform"><header className="platform-head"><b>Case Management</b></header>
    {door === "away" && <main className="platform-main"><p role="status">{t("The system does not answer just now.")} {t("The page keeps asking.")}</p></main>}
    {door === "shut" && <main className="platform-main"><h1>{t("Platform")}</h1>
      <p>{t("Sign in to the home organisation as a platform administrator, then open this page again.")}</p>
      {home && <a className="btn" href={`/${home}/login`}>{t("Sign in")}</a>}</main>}
  </div>;
}
