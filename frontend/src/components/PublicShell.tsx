"use client";
// The frame of the pages for everyone: the look of the organisation, the
// language, and a way to the sign-in for those who work there.
import { useState } from "react";
import { currentLang, setLang, t } from "@/lib/i18n";
import { tx } from "@/lib/text";
import { usePublicHome } from "@/lib/public";
import { useTheme } from "@/lib/theme";
import { NoticeText } from "./Notice";
import Link from "./TLink";

export default function PublicShell({ children }: { children: React.ReactNode }) {
  const theme = useTheme();
  const { data } = usePublicHome();
  const [open, setOpen] = useState(false);
  const logo = theme.now?.theme.logo || theme.logo;
  const other = currentLang() === "th" ? "en" : "th";
  return (
    <div className="shell shell-wide pu">
      <a className="skip" href="#main">{t("Skip to content")}</a>
      <header className="hdr">
        <Link href="/public" className="pu-name">{logo && <img className="hdr-logo" src={logo} alt="" />}<b>{theme.org || data?.org || theme.product || "Case Management"}</b></Link>
        <div className="hdr-sp" />
        <div className="pu-act"><button onClick={() => setLang(other)} lang={other}>{other === "en" ? "EN" : "ไทย"}</button><Link href="/login">{t("Staff sign-in")}</Link></div>
      </header>
      <main className="main" id="main" tabIndex={-1}><div className="pu-in">{children}</div>
        <footer className="app-foot pu-foot">
          {theme.footer && <span>{theme.footer}</span>}
          {data?.notice && <button className="link" onClick={() => setOpen(true)}>{tx(data.notice.notice.title) || t("Privacy notice")}</button>}
          <Link href="/cookies">{t("Cookies")}</Link>
          {open && data?.notice && <NoticeText n={data.notice} onClose={() => setOpen(false)} />}
        </footer></main>
    </div>
  );
}
