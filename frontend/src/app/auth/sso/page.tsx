"use client";
// Where the outside sign-in comes back: the server set the session cookie and
// put who signed in (or the reason it failed) in the address fragment, which never reaches a server.
import { useEffect, useState } from "react";
import { useRouter } from "@/lib/nav";
import Link from "@/components/TLink";
import { t } from "@/lib/i18n";
import { keepProviderSession, takeNext } from "@/lib/localAuth";

export default function SsoReturn() {
  const r = useRouter();
  const [e, setE] = useState<string>();
  const [again, setAgain] = useState(false); // opened by a page whose session ended
  useEffect(() => {
    const q = new URLSearchParams(location.hash.slice(1));
    history.replaceState(null, "", location.pathname);
    const exp = Number(q.get("exp"));
    if (exp) {
      try { keepProviderSession(exp, JSON.parse(q.get("user") || "{}")); const n = takeNext(); if (n === "/auth/again") { setAgain(true); window.close(); } else r.replace(n); return; } catch { /* bad hand-back */ }
    }
    setE(q.get("error") || t("The sign-in was not completed"));
  }, [r]);
  if (again) return <div className="login"><div className="login-card"><h2>{t("You are signed in")}</h2><p>{t("Close this tab and go on in the page you had open.")}</p><div className="bar"><Link className="btn" href="/">{t("Open the first page")}</Link></div></div></div>;
  if (!e) return <div className="login" />;
  return (
    <div className="login">
      <div className="login-card">
        <h2>{t("Sign in")}</h2>
        <div className="err">{e}</div>
        <div className="bar"><Link className="btn" href="/login">{t("Back to sign-in")}</Link></div>
      </div>
    </div>
  );
}
