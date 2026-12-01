"use client";
// Sign-in. Built-in e-mail and password accounts (AUTH=local), SSO through
// OIDC, or — in development only — picking an existing account.
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import { setSession } from "@/lib/api";
import Dropdown from "@/components/Dropdown";
import { Err, Field } from "@/components/ui";
import { oidc, oidcEnabled, signIn } from "@/lib/oidc";
import { AuthConfig, authConfig, Challenge, lastEmail, localSignIn, localSignInCode, localToken, sendSignInCode } from "@/lib/localAuth";
import MfaSetup from "@/components/MfaSetup";
import ChangePassword from "@/components/ChangePassword";
import { useTheme } from "@/lib/theme";

type Account = { id: string; name: string; roles: string[] };

export default function Login() {
  const theme = useTheme();
  const [cfg, setCfg] = useState<AuthConfig | null>(null);
  useEffect(() => {
    authConfig().then((c) => {
      const q = new URLSearchParams(location.search);
      // the organisation's own sign-in is the one way in; ?local=1 is the break-glass password form
      if (c.mode === "local" && c.provider && q.get("local") !== "1" && q.get("change") !== "1" && q.get("mfa") !== "1") {
        let hint = "";
        try { hint = localStorage.getItem("cm.lastEmail") ?? ""; } catch { /* storage blocked */ }
        location.replace(c.provider.start + (hint ? `?login_hint=${encodeURIComponent(hint)}` : ""));
        return;
      }
      setCfg(c);
    });
  }, []);
  if (!cfg) return <div className="login" />;
  return (
    <div className="login">
      <div className="login-brand">{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}<span>{theme.product || "Case Management"}</span></div>
      {theme.org && <div className="muted">{theme.org}</div>}
      {cfg.mode === "local" ? <LocalSignIn signUpOpen={cfg.signUpOpen} provider={cfg.provider} /> : <>
        {oidcEnabled() && <div className="bar"><button className="btn" onClick={() => signIn("/")}>{t("Sign in with SSO")}</button></div>}
        {cfg.mode === "dev" && (!oidcEnabled() || oidc.devLogin) && <DevSignIn />}
      </>}
    </div>
  );
}

function LocalSignIn({ signUpOpen, provider }: { signUpOpen: boolean; provider?: AuthConfig["provider"] }) {
  const r = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [change, setChange] = useState(false);
  const [setup, setSetup] = useState(false);
  const [ch, setCh] = useState<Challenge>();
  useEffect(() => {
    setEmail(lastEmail());
    const q = new URLSearchParams(location.search);
    if (q.get("change") === "1" && localToken()) setChange(true);
    if (q.get("mfa") === "1" && localToken()) setSetup(true);
  }, []);
  const next = () => new URLSearchParams(location.search).get("next") || "/";
  const after = (res: { mustChange?: boolean; mfaSetup?: boolean }) => {
    if (res.mustChange) setChange(true);
    else if (res.mfaSetup) setSetup(true);
    else r.replace(next());
  };
  if (change) return <ChangePassword current={password} onDone={() => { setChange(false); if (localToken()) after({ mfaSetup: setup }); }} />;
  if (setup) return <div className="login-card"><h2>{t("Second factor")}</h2><MfaSetup onDone={() => r.replace(next())} /></div>;
  if (ch) return <CodeStep ch={ch} onDone={after} onRestart={() => { setCh(undefined); setPassword(""); }} />;
  return (
    <form className="login-card" onSubmit={async (ev) => {
      ev.preventDefault(); setBusy(true); setE(undefined);
      try { const res = await localSignIn(email, password); if (res.mfa) setCh(res.mfa); else after(res); }
      catch (x) { setE((x as Error).message); } finally { setBusy(false); }
    }}>
      <h2>{t("Sign in")}</h2>
      <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={email} onChange={(x) => setEmail(x.target.value)} autoFocus={!email} /></Field>
      <Field label={t("Password")}><input type="password" autoComplete="current-password" required value={password} onChange={(x) => setPassword(x.target.value)} autoFocus={!!email} /></Field>
      <Err e={e} />
      <button className="btn login-go" disabled={busy || !email || !password}>{t("Sign in")}</button>
      {signUpOpen && <div className="small login-alt">{t("No account?")} <Link href="/signup">{t("Create one")}</Link></div>}
    </form>
  );
}

function CodeStep({ ch, onDone, onRestart }: { ch: Challenge; onDone: (r: { mustChange?: boolean; mfaSetup?: boolean }) => void; onRestart: () => void }) {
  const [method, setMethod] = useState(ch.methods[0] ?? "totp");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(!!ch.sent);
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const labels: Record<string, string> = { totp: t("Authenticator"), recovery: t("Recovery code"), email: t("E-mail code") };
  return (
    <form className="login-card" onSubmit={async (ev) => {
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

function DevSignIn() {
  const r = useRouter();
  const [id, setId] = useState("");
  const [name, setName] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const [personas, setPersonas] = useState<Account[]>([]);
  useEffect(() => { fetch("/api/dev/accounts").then((x) => (x.ok ? x.json() : [])).then((x) => setPersonas(x ?? [])).catch(() => {}); }, []);
  const all = Array.from(new Set(personas.flatMap((p) => p.roles ?? [])));
  return <>
    <div className="login-grid">
      {personas.map((p) => (
        <button key={p.id} className="persona" onClick={() => { setSession(p); r.replace("/"); }}>
          <div>{p.name || p.id}</div><div className="muted small">{(p.roles ?? []).join(", ")}</div>
        </button>
      ))}
    </div>
    <h3>{t("Custom")}</h3>
    <div className="row3">
      <Field label={t("User ID")}><input value={id} onChange={(e) => setId(e.target.value)} /></Field>
      <Field label={t("Name")}><input value={name} onChange={(e) => setName(e.target.value)} /></Field>
      <Field label={t("Role")}><Dropdown multiple allowCustom options={all.map((x) => ({ value: x, label: x }))} value={roles} onChange={setRoles} /></Field>
    </div>
    <button className="btn" disabled={!id || !roles.length} onClick={() => { setSession({ id, name: name || id, roles }); r.replace("/"); }}>{t("Sign in")}</button>
  </>;
}
