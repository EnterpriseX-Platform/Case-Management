"use client";
// Sign-in. Built-in e-mail and password accounts (AUTH=local), SSO through
// OIDC, or — in development only — picking an existing account.
import { t } from "@/lib/i18n";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { setSession } from "@/lib/api";
import Dropdown from "@/components/Dropdown";
import { Err, Field } from "@/components/ui";
import { oidc, oidcEnabled, signIn } from "@/lib/oidc";
import { AuthConfig, authConfig, lastEmail, localSignIn, localToken } from "@/lib/localAuth";
import ChangePassword from "@/components/ChangePassword";
import { useTheme } from "@/lib/theme";

type Account = { id: string; name: string; roles: string[] };

export default function Login() {
  const theme = useTheme();
  const [cfg, setCfg] = useState<AuthConfig | null>(null);
  useEffect(() => { authConfig().then(setCfg); }, []);
  if (!cfg) return <div className="login" />;
  return (
    <div className="login">
      <div className="login-brand">{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}<span>{theme.product || "Case Management"}</span></div>
      {theme.org && <div className="muted">{theme.org}</div>}
      {cfg.mode === "local" ? <LocalSignIn signUpOpen={cfg.signUpOpen} /> : <>
        {oidcEnabled() && <div className="bar"><button className="btn" onClick={() => signIn("/")}>{t("Sign in with SSO")}</button></div>}
        {cfg.mode === "dev" && (!oidcEnabled() || oidc.devLogin) && <DevSignIn />}
      </>}
    </div>
  );
}

function LocalSignIn({ signUpOpen }: { signUpOpen: boolean }) {
  const r = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [change, setChange] = useState(false);
  useEffect(() => {
    setEmail(lastEmail());
    if (new URLSearchParams(location.search).get("change") === "1" && localToken()) setChange(true);
  }, []);
  const next = () => new URLSearchParams(location.search).get("next") || "/";
  if (change) return <ChangePassword current={password} onDone={() => r.replace(next())} />;
  return (
    <form className="login-card" onSubmit={async (ev) => {
      ev.preventDefault(); setBusy(true); setE(undefined);
      try { const res = await localSignIn(email, password); if (res.mustChange) setChange(true); else r.replace(next()); }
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
