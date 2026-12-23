"use client";
// Around the pages of the platform (/admin, /platform/runtime), which stand
// outside every organisation: the bar with their addresses, and the door. For
// platform administrators, signed in to the home organisation.
import { useEffect, useState } from "react";
import IdleNotice from "@/components/IdleNotice";
import SignInAgain from "@/components/SignInAgain";
import { api, ApiError, getSession } from "@/lib/api";
import { t } from "@/lib/i18n";
import { setTenantOverride } from "@/lib/tenant";

const PAGES = [{ href: "/platform", label: "Organisations" }, { href: "/platform/runtime", label: "Runtime" }];

export function PlatformHead({ at }: { at: string }) {
  return <header className="platform-head"><b>Case Management</b><nav className="ru-nav" aria-label={t("Platform")}>
    {/* loaded anew: the frame around the pages of an organisation must not come up here */}
    {PAGES.map((x) => <a key={x.href} href={x.href} aria-current={x.href === at ? "page" : undefined}>{t(x.label)}</a>)}</nav></header>;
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
  return <div className="platform"><PlatformHead at={at} />
    {door === "away" && <main className="platform-main"><p role="status">{t("The system does not answer just now.")} {t("The page keeps asking.")}</p></main>}
    {door === "shut" && <main className="platform-main"><h1>{t("Platform")}</h1>
      <p>{t("Sign in to the home organisation as a platform administrator, then open this page again.")}</p>
      {home && <a className="btn" href={`/${home}/login`}>{t("Sign in")}</a>}</main>}
    {door === "open" && <><SignInAgain /><IdleNotice me={getSession()?.id} /><main className="platform-main ru-main">{children(home)}</main></>}
  </div>;
}
