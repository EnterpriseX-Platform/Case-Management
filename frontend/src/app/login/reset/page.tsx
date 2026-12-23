"use client";
// A forgotten password. Without a link: ask for one. With the link from the
// e-mail (its secret stands after the #, which no server sees): choose anew.
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useEffect, useState } from "react";
import { Err, Field } from "@/components/ui";
import { askReset, lastEmail, resetPassword } from "@/lib/localAuth";
import { useTheme } from "@/lib/theme";

export default function Reset() {
  const theme = useTheme();
  const [token, setToken] = useState<string>();
  const [email, setEmail] = useState("");
  const [pw, setPw] = useState("");
  const [again, setAgain] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<"sent" | "saved">();
  useEffect(() => {
    setToken(location.hash.slice(1)); setEmail(lastEmail());
    if (location.hash) history.replaceState(null, "", location.pathname); // not in the history of a shared computer
  }, []);
  if (token === undefined) return <div className="login" />;
  const send = async (ev: React.FormEvent) => {
    ev.preventDefault(); setBusy(true); setE(undefined);
    try { if (token) await resetPassword(token, pw); else await askReset(email); setDone(token ? "saved" : "sent"); }
    catch (x) { setE((x as Error).message); } finally { setBusy(false); }
  };
  return (
    <div className="login">
      <div className="login-brand">{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}<span>{theme.product || "Case Management"}</span></div>
      <form className="login-card" onSubmit={send}>
        <h2>{done === "sent" ? t("Look in your e-mail") : done ? t("The new password is saved") : token ? t("Choose a new password") : t("Forgot your password?")}</h2>
        {done === "sent" ? <p>{t("If this address has an account, a link to choose a new password is on its way. It works for 30 minutes.")}</p>
          : done ? <p>{t("Sign in with it now. Other devices were signed out.")}</p>
          : token ? <>
            <Field label={t("New password")}><input type="password" autoComplete="new-password" required minLength={8} value={pw} onChange={(x) => setPw(x.target.value)} autoFocus /></Field>
            <Field label={t("New password again")}><input type="password" autoComplete="new-password" required value={again} onChange={(x) => setAgain(x.target.value)} /></Field>
            {!!again && pw !== again && <div className="ferr">{t("The passwords are not the same")}</div>}
          </> : <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={email} onChange={(x) => setEmail(x.target.value)} autoFocus /></Field>}
        <Err e={e} />
        {!done && <button className="btn login-go" disabled={busy || (token ? pw.length < 8 || pw !== again : !email)}>{token ? t("Save password") : t("Send the link")}</button>}
        <div className="small login-alt">{e && token ? <button type="button" className="link" onClick={() => { setToken(""); setE(undefined); }}>{t("Ask for a new link")}</button> : <Link href="/login">{t("Back to sign in")}</Link>}</div>
      </form>
    </div>
  );
}
