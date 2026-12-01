"use client";
// Confirms the e-mail address of a registration (link from the e-mail).
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useEffect, useState } from "react";
import { Err } from "@/components/ui";
import { verifyEmail } from "@/lib/localAuth";
import { useTheme } from "@/lib/theme";

export default function Verify() {
  const theme = useTheme();
  const [st, setSt] = useState<string>();
  const [e, setE] = useState<string>();
  useEffect(() => {
    const tok = new URLSearchParams(location.search).get("token") ?? "";
    verifyEmail(tok).then(setSt).catch((x) => setE((x as Error).message));
  }, []);
  return (
    <div className="login">
      <div className="login-brand">{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}<span>{theme.product || "Case Management"}</span></div>
      {(st || e) && <div className="login-card">
        <h2>{e ? t("Link not valid") : st === "approved" ? t("E-mail confirmed") : t("Waiting for approval")}</h2>
        <Err e={e} />
        <Link className="small" href="/login">{t("Back to sign in")}</Link>
      </div>}
    </div>
  );
}
