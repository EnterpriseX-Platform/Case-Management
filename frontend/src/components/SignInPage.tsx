"use client";
// The page around everything before one is signed in: whose system it is on
// the left, what to fill in on the right.
import Link from "@/components/TLink";
import Mark from "@lowcode/ui/Mark";
import { useTheme } from "@lowcode/look/theme";
import { currentLang, setLang, t } from "@/lib/i18n";
import { tenant } from "@/lib/tenant";

export default function SignInPage({ children, wide }: { children?: React.ReactNode; wide?: boolean }) {
  const theme = useTheme(), other = currentLang() === "th" ? "en" : "th", name = theme.product || "Case Management";
  const brand = <>{theme.logo ? <img src={theme.logo} alt="" /> : <Mark size={44} />}<span><b>{name}</b>{theme.org && <small>{theme.org}</small>}</span></>;
  return <div className="si">
    <aside className="si-side"><div className="si-brand">{brand}</div>
      {/* a case on its way through its stages */}
      <svg className="si-art" viewBox="0 0 640 360" aria-hidden preserveAspectRatio="xMinYMax slice">{[0, 1, 2, 3].map((i) => <path key={i} className={"s" + i} d={`M${-60 + i * 180} 40h150l80 140-80 140H${-60 + i * 180}l80-140z`} />)}</svg></aside>
    <main className="si-main">
      <button type="button" className="si-lang" lang={other} onClick={() => setLang(other)}>{other === "en" ? "English" : "ภาษาไทย"}</button>
      <div className={"si-box" + (wide ? " si-wide" : "")}><div className="si-brand si-small">{brand}</div>{children}</div>
      <footer>{theme.footer && <span>{theme.footer}</span>}{tenant() && <><Link href="/public">{t("Services for everyone")}</Link><Link href="/cookies">{t("Cookies")}</Link></>}</footer>
    </main>
  </div>;
}
