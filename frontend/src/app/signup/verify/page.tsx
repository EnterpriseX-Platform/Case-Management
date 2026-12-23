"use client";
// Confirms the e-mail address of a registration (link from the e-mail).
import { t } from "@/lib/i18n";
import SignInPage from "@/components/SignInPage";
import Link from "@/components/TLink";
import { useEffect, useState } from "react";
import { Err } from "@/components/ui";
import { verifyEmail } from "@/lib/localAuth";

export default function Verify() {
  const [st, setSt] = useState<string>();
  const [e, setE] = useState<string>();
  useEffect(() => {
    const tok = new URLSearchParams(location.search).get("token") ?? "";
    verifyEmail(tok).then(setSt).catch((x) => setE((x as Error).message));
  }, []);
  return (
    <SignInPage>
      {(st || e) && <div className="login-card">
        <h2>{e ? t("Link not valid") : st === "approved" ? t("E-mail confirmed") : t("Waiting for approval")}</h2>
        <Err e={e} />
        <Link className="small" href="/login">{t("Back to sign in")}</Link>
      </div>}
    </SignInPage>
  );
}
