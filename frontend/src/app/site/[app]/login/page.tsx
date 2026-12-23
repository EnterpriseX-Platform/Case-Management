"use client";
// Sign-in for visitors, and the way to an account.
import { useEffect, useState } from "react";
import MfaSetup from "@/components/MfaSetup";
import Link from "@/components/TLink";
import { SitePage } from "@/components/site/parts";
import { PasswordForm, SignInForm } from "@/components/site/SignForms";
import { t } from "@/lib/i18n";
import { localSession, nextPage } from "@/lib/localAuth";
import { useRouter } from "@/lib/nav";
import { useSite } from "@/lib/site";

/** Where to go after signing in: the page asked for, else one's own requests. */
const after = () => (new URLSearchParams(location.search).get("next") ? nextPage() : "/me");
export default function Login() {
  const r = useRouter(), { site } = useSite(), [ask, setAsk] = useState("");
  useEffect(() => { const q = new URLSearchParams(location.search); if (localSession()) setAsk(q.get("change") === "1" ? "change" : q.get("mfa") === "1" ? "factor" : ""); }, []);
  const done = () => r.replace(after());
  if (!site) return null;
  if (ask === "factor") return <SitePage title={t("Second factor")} narrow><MfaSetup onDone={done} /></SitePage>;
  if (ask) return <SitePage title={t("Choose a new password")} narrow><PasswordForm onDone={done} /></SitePage>;
  return <SitePage title={t("Sign in")} narrow><div className="st-split"><SignInForm onDone={done} below={<p className="st-alt"><Link href="/login/reset">{t("Forgot your password?")}</Link></p>} />
    {site.signUp !== false && <section><h2>{t("New here?")}</h2><p>{t("With an account you find all your requests in one place, go on with a form on another device, and need no code.")}</p><Link className="btn-o" href={`/signup${typeof location === "undefined" ? "" : location.search}`}>{t("Create an account")}</Link>
      {site.accounts === "offered" && <p className="st-alt">{t("You can also send a request without one.")} <Link href="/services">{t("See the services")}</Link></p>}</section>}</div></SitePage>;
}
