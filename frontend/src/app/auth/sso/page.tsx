"use client";
// Where the outside sign-in comes back: the server put the session (or the
// reason it failed) in the address fragment, which never reaches a server.
import { useEffect, useState } from "react";
import { useRouter } from "@/lib/nav";
import Link from "@/components/TLink";
import { t } from "@/lib/i18n";
import { keepProviderSession } from "@/lib/localAuth";

export default function SsoReturn() {
  const r = useRouter();
  const [e, setE] = useState<string>();
  useEffect(() => {
    const q = new URLSearchParams(location.hash.slice(1));
    history.replaceState(null, "", location.pathname);
    const tok = q.get("token"), exp = Number(q.get("exp"));
    if (tok && exp) {
      try { keepProviderSession(tok, exp, JSON.parse(q.get("user") || "{}")); r.replace("/"); return; } catch { /* bad hand-back */ }
    }
    setE(q.get("error") || t("The sign-in was not completed"));
  }, [r]);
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
