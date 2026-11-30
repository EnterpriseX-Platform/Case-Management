"use client";
// Development sign-in. In production identities come from the IAM/OIDC
// gateway; this page lets testers act as any role.
import { t } from "@/lib/i18n";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { setSession } from "@/lib/api";
import Dropdown from "@/components/Dropdown";
import { Field } from "@/components/ui";
import { oidc, oidcEnabled, signIn } from "@/lib/oidc";
import { useTheme } from "@/lib/theme";

type Account = { id: string; name: string; roles: string[] };

export default function Login() {
  const theme = useTheme();
  const r = useRouter();
  const [id, setId] = useState("");
  const [name, setName] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  // development sign-in: the accounts that exist in this system (never with SSO)
  const [personas, setPersonas] = useState<Account[]>([]);
  useEffect(() => { fetch("/api/dev/accounts").then((x) => (x.ok ? x.json() : [])).then((x) => setPersonas(x ?? [])).catch(() => {}); }, []);
  const all = Array.from(new Set(personas.flatMap((p) => p.roles ?? [])));
  return (
    <div className="login">
      <h1>{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}{theme.product || "Case Management"}</h1>{theme.org && <div className="muted">{theme.org}</div>}
      {oidcEnabled() && (
        <div className="bar"><button className="btn" onClick={() => signIn("/")}>{t("Sign in with SSO")}</button></div>
      )}
      {(!oidcEnabled() || oidc.devLogin) && <>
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
      </>}
    </div>
  );
}
