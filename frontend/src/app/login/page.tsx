"use client";
// Sign-in. Built-in e-mail and password accounts (AUTH=local), SSO through
// OIDC, or — in development only — picking an existing account.
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import { setSession } from "@/lib/api";
import Dropdown from "@/components/Dropdown";
import { Field } from "@/components/ui";
import { oidc, oidcEnabled, signIn } from "@/lib/oidc";
import { AuthConfig, authConfig, keepNext, localSession, nextPage } from "@/lib/localAuth";
import PasswordSignIn from "@/components/SignIn";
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
        keepNext(nextPage()); // the outside sign-in comes back to /auth/sso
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
      {cfg.mode === "local" ? <LocalSignIn signUpOpen={cfg.signUpOpen} reset={!!cfg.reset} /> : <>
        {oidcEnabled() && <div className="bar"><button className="btn" onClick={() => signIn(nextPage())}>{t("Sign in with SSO")}</button></div>}
        {cfg.mode === "dev" && (!oidcEnabled() || oidc.devLogin) && <DevSignIn />}
      </>}
    </div>
  );
}

function LocalSignIn({ signUpOpen, reset }: { signUpOpen: boolean; reset: boolean }) {
  const r = useRouter();
  const [password, setPassword] = useState("");
  const [change, setChange] = useState(false);
  const [setup, setSetup] = useState(false);
  useEffect(() => {
    const q = new URLSearchParams(location.search);
    if (q.get("change") === "1" && localSession()) setChange(true);
    if (q.get("mfa") === "1" && localSession()) setSetup(true);
  }, []);
  const after = (res: { mustChange?: boolean; mfaSetup?: boolean }) => {
    if (res.mustChange) setChange(true);
    else if (res.mfaSetup) setSetup(true);
    else r.replace(nextPage());
  };
  if (change) return <ChangePassword current={password} onDone={() => { setChange(false); if (localSession()) after({ mfaSetup: setup }); }} />;
  if (setup) return <div className="login-card"><h2>{t("Second factor")}</h2><MfaSetup onDone={() => r.replace(nextPage())} /></div>;
  return <PasswordSignIn onDone={(res, pw) => { setPassword(pw); after(res); }}
    below={(reset || signUpOpen) && <div className="small login-alt">
      {reset && <div><Link href="/login/reset">{t("Forgot your password?")}</Link></div>}
      {signUpOpen && <div>{t("No account?")} <Link href="/signup">{t("Create one")}</Link></div>}</div>} />;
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
        <button key={p.id} className="persona" onClick={() => { setSession(p); r.replace(nextPage()); }}>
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
    <button className="btn" disabled={!id || !roles.length} onClick={() => { setSession({ id, name: name || id, roles }); r.replace(nextPage()); }}>{t("Sign in")}</button>
  </>;
}
