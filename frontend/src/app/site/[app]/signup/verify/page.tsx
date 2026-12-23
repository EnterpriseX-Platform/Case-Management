"use client";
// The link of the e-mail, and the password the account was asked for with:
// anybody can ask for an account with the address of somebody else, so the
// link alone opens none. Both together are a sign-in.
import { useEffect, useState } from "react";
import Link from "@/components/TLink";
import { SitePage } from "@/components/site/parts";
import { useStep } from "@/components/site/SignForms";
import { Err, Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import { openAccount } from "@/lib/localAuth";
import { useRouter } from "@/lib/nav";

export default function Verify() {
  const r = useRouter(), s = useStep(), [tok, setTok] = useState<string>(), [pw, setPw] = useState("");
  useEffect(() => { setTok(location.hash.slice(1)); history.replaceState(null, "", location.pathname); }, []); // not in the history of a shared computer
  if (tok === undefined) return null;
  const again = <p className="st-alt"><Link href="/login">{t("Sign in")}</Link> <Link href="/signup">{t("Create an account")}</Link></p>;
  if (!tok) return <SitePage title={t("This link does not work any more")} intro={t("It was used already, or it is too old. Sign in, or create the account again to get a new one.")} narrow>{again}</SitePage>;
  return <SitePage title={t("Open your account")} intro={t("Type the password you chose when you asked for the account. Your address is then confirmed.")} narrow>
    <form className="st-form" onSubmit={s.submit(async () => { try { await openAccount(tok, pw); } catch (x) { setPw(""); throw new Error(t((x as Error).message)); } r.replace("/me"); })}>
      <Field label={t("Password")}><input type="password" autoComplete="current-password" required autoFocus value={pw} onChange={(x) => setPw(x.target.value)} /></Field>
      <Err e={s.e} /><button className="btn st-wide" disabled={s.busy}>{t("Open my account")}</button>{s.e && again}</form></SitePage>;
}
