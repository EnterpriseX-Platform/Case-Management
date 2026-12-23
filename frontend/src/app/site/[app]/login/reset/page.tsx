"use client";
// A forgotten password. Without a link: ask for one. With the link from the
// e-mail (its secret stands after the #, which no server sees): choose anew.
import { useEffect, useState } from "react";
import Link from "@/components/TLink";
import { SitePage } from "@/components/site/parts";
import { NewPassword, useStep } from "@/components/site/SignForms";
import { Err, Field } from "@/components/ui";
import { t } from "@/lib/i18n";
import { askReset, lastEmail, resetPassword } from "@/lib/localAuth";

export default function Reset() {
  const [token, setToken] = useState<string>(), [email, setEmail] = useState(""), [pw, setPw] = useState(""), [again, setAgain] = useState(""), [done, setDone] = useState<"sent" | "saved">(), s = useStep();
  useEffect(() => { setToken(location.hash.slice(1)); setEmail(lastEmail()); if (location.hash) history.replaceState(null, "", location.pathname); }, []); // not in the history of a shared computer
  if (token === undefined) return null;
  if (done === "sent") return <SitePage title={t("Look in your e-mail")} intro={t("If this address has an account, a link to choose a new password is on its way. It works for 30 minutes.")} narrow><Link className="btn-o" href="/login">{t("Back to sign in")}</Link></SitePage>;
  if (done) return <SitePage title={t("The new password is saved")} intro={t("Sign in with it now. Other devices were signed out.")} narrow><Link className="btn" href="/login">{t("Sign in")}</Link></SitePage>;
  return <SitePage title={t(token ? "Choose a new password" : "Forgot your password?")} intro={token ? undefined : t("We send a link to your e-mail address with which you choose a new one.")} narrow back={{ href: "/login", label: t("Back to sign in") }}>
    <form className="st-form" onSubmit={s.submit(async () => { if (token) await resetPassword(token, pw); else await askReset(email); setDone(token ? "saved" : "sent"); })}>
      {token ? <NewPassword pw={pw} again={again} set={(a, b) => { setPw(a); setAgain(b); }} /> : <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={email} onChange={(x) => setEmail(x.target.value)} autoFocus /></Field>}
      <Err e={s.e} /><button className="btn st-wide" disabled={s.busy}>{t(token ? "Save password" : "Send the link")}</button>
      {s.e && token && <button type="button" className="link" onClick={() => { setToken(""); s.setE(undefined); }}>{t("Ask for a new link")}</button>}</form></SitePage>;
}
