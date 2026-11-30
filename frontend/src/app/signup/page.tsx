"use client";
// Create an account (only when an administrator has opened sign-up).
import { t } from "@/lib/i18n";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Err, Field } from "@/components/ui";
import { authConfig, localSignUp } from "@/lib/localAuth";
import { useTheme } from "@/lib/theme";

export default function SignUp() {
  const theme = useTheme();
  const r = useRouter();
  const [open, setOpen] = useState<boolean | null>(null);
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [pw, setPw] = useState("");
  const [again, setAgain] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => { authConfig().then((c) => setOpen(c.mode === "local" && c.signUpOpen)); }, []);
  return (
    <div className="login">
      <div className="login-brand">{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}<span>{theme.product || "Case Management"}</span></div>
      {open === false && <div className="login-card"><h2>{t("Sign-up is closed")}</h2><div className="small">{t("Ask an administrator for an account.")}</div><Link className="small" href="/login">{t("Back to sign in")}</Link></div>}
      {open && (
        <form className="login-card" onSubmit={async (ev) => {
          ev.preventDefault(); setBusy(true); setE(undefined);
          try { await localSignUp(email, name, pw); r.replace("/"); } catch (x) { setE((x as Error).message); } finally { setBusy(false); }
        }}>
          <h2>{t("Create an account")}</h2>
          <Field label={t("Name")}><input autoComplete="name" value={name} onChange={(x) => setName(x.target.value)} autoFocus /></Field>
          <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={email} onChange={(x) => setEmail(x.target.value)} /></Field>
          <Field label={t("Password")}><input type="password" autoComplete="new-password" required minLength={8} value={pw} onChange={(x) => setPw(x.target.value)} /></Field>
          <Field label={t("Password again")}><input type="password" autoComplete="new-password" required value={again} onChange={(x) => setAgain(x.target.value)} /></Field>
          {!!again && pw !== again && <div className="ferr">{t("The passwords are not the same")}</div>}
          <Err e={e} />
          <button className="btn login-go" disabled={busy || !email || pw.length < 8 || pw !== again}>{t("Create account")}</button>
          <div className="small login-alt">{t("Have an account?")} <Link href="/login">{t("Sign in")}</Link></div>
        </form>
      )}
    </div>
  );
}
