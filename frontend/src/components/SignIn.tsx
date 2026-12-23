"use client";
// E-mail, password and the second step. Used by the sign-in page and by the
// layer that asks again when a session ended in the middle of the work.
import { useEffect, useState } from "react";
import { t } from "@/lib/i18n";
import { Challenge, lastEmail, localSignIn, localSignInCode, Result, sendSignInCode } from "@/lib/localAuth";
import { Err, Field } from "./ui";

export default function PasswordSignIn({ onDone, below, plain }: { onDone: (res: Result, password: string) => void; below?: React.ReactNode; plain?: boolean }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [ch, setCh] = useState<Challenge>();
  useEffect(() => { setEmail(lastEmail()); }, []);
  if (ch) return <CodeStep ch={ch} plain={plain} onDone={(r) => onDone(r, password)} onRestart={() => { setCh(undefined); setPassword(""); }} />;
  return (
    <form className={plain ? "" : "login-card"} onSubmit={async (ev) => {
      ev.preventDefault(); setBusy(true); setE(undefined);
      try { const res = await localSignIn(email, password); if (res.mfa) setCh(res.mfa); else onDone(res, password); }
      catch (x) { setE((x as Error).message); } finally { setBusy(false); }
    }}>
      {!plain && <h2>{t("Sign in")}</h2>}
      <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={email} onChange={(x) => setEmail(x.target.value)} autoFocus={!email} /></Field>
      <Field label={t("Password")}><input type="password" autoComplete="current-password" required value={password} onChange={(x) => setPassword(x.target.value)} autoFocus={!!email} /></Field>
      <Err e={e} />
      <button className="btn login-go" disabled={busy || !email || !password}>{t("Sign in")}</button>
      {below}
    </form>
  );
}

function CodeStep({ ch, plain, onDone, onRestart }: { ch: Challenge; plain?: boolean; onDone: (r: Result) => void; onRestart: () => void }) {
  const [method, setMethod] = useState(ch.methods[0] ?? "totp");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(!!ch.sent);
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const labels: Record<string, string> = { totp: t("Authenticator"), recovery: t("Recovery code"), email: t("E-mail code") };
  return (
    <form className={plain ? "" : "login-card"} onSubmit={async (ev) => {
      ev.preventDefault(); setBusy(true); setE(undefined);
      try { onDone(await localSignInCode(ch.ticket, method, code)); } catch (x) { setE((x as Error).message); setCode(""); } finally { setBusy(false); }
    }}>
      <h2>{t("Verification code")}</h2>
      {ch.methods.length > 1 && <div className="seg">{ch.methods.map((m) => (
        <button type="button" key={m} className={m === method ? "on" : ""} onClick={() => { setMethod(m); setCode(""); setE(undefined); }}>{labels[m] ?? m}</button>
      ))}</div>}
      <Field label={labels[method] ?? t("Code")}>
        <input className="code-in" autoComplete="one-time-code" inputMode={method === "recovery" ? "text" : "numeric"} maxLength={method === "recovery" ? 11 : 6} required autoFocus value={code} onChange={(x) => setCode(x.target.value)} />
      </Field>
      {method === "email" && <button type="button" className="btn-s" onClick={async () => { try { await sendSignInCode(ch.ticket); setSent(true); } catch (x) { setE((x as Error).message); } }}>{sent ? t("Send again") : t("Send code")}</button>}
      <Err e={e} />
      <button className="btn login-go" disabled={busy || !code}>{t("Verify")}</button>
      <div className="small login-alt"><button type="button" className="link" onClick={onRestart}>{t("Back to sign in")}</button></div>
    </form>
  );
}
