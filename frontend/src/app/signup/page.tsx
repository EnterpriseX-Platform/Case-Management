"use client";
// Create an account (only when an administrator has opened sign-up).
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import Dropdown from "@/components/Dropdown";
import { Err, Field } from "@/components/ui";
import { authConfig, localSignUp, SignUpOptions, signUpOptions } from "@/lib/localAuth";
import { useTheme } from "@/lib/theme";

export default function SignUp() {
  const theme = useTheme();
  const r = useRouter();
  const [open, setOpen] = useState<boolean | null>(null);
  const [opt, setOpt] = useState<SignUpOptions | null>(null);
  const [orgs, setOrgs] = useState<{ code: string; name: string }[]>([]);
  const [f, setF] = useState({ email: "", name: "", phone: "", position: "", userType: "", organization: "" });
  const [pw, setPw] = useState("");
  const [again, setAgain] = useState("");
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  useEffect(() => {
    authConfig().then(async (c) => {
      const on = c.mode === "local" && c.signUpOpen;
      if (on) {
        const o = await signUpOptions();
        setOpt(o);
        if (o?.organizations) fetch("/api/auth/organizations").then((x) => (x.ok ? x.json() : [])).then(setOrgs).catch(() => {});
      }
      setOpen(on);
    });
  }, []);
  const min = opt?.minLength ?? 8;
  const set = (k: keyof typeof f) => (x: { target: { value: string } }) => setF({ ...f, [k]: x.target.value });
  const ready = !!f.email && !!f.name && pw.length >= min && pw === again && (!opt?.userTypes.length || !!f.userType) && (!opt?.requireOrganization || !!f.organization);
  return (
    <div className="login">
      <div className="login-brand">{theme.logo && <img className="login-logo" src={theme.logo} alt="" />}<span>{theme.product || "Case Management"}</span></div>
      {open === false && <div className="login-card"><h2>{t("Sign-up is closed")}</h2><div className="small">{t("Ask an administrator for an account.")}</div><Link className="small" href="/login">{t("Back to sign in")}</Link></div>}
      {sent && <div className="login-card"><h2>{t("Check your e-mail")}</h2><div className="small">{f.email}</div><Link className="small" href="/login">{t("Back to sign in")}</Link></div>}
      {open && !sent && (
        <form className="login-card" onSubmit={async (ev) => {
          ev.preventDefault(); setBusy(true); setE(undefined);
          try {
            const res = await localSignUp({ ...f, password: pw });
            if (res.user?.id) r.replace("/"); else setSent(true);
          } catch (x) { setE((x as Error).message); } finally { setBusy(false); }
        }}>
          <h2>{t("Create an account")}</h2>
          {!!opt?.userTypes.length && <Field label={t("User type")}><Dropdown options={opt.userTypes.map((x) => ({ value: x.key, label: x.label }))} value={f.userType} onChange={(v) => setF({ ...f, userType: v })} /></Field>}
          {opt?.organizations && <Field label={t("Organisation")}><Dropdown options={orgs.map((o) => ({ value: o.code, label: o.name, hint: o.code }))} value={f.organization} onChange={(v) => setF({ ...f, organization: v })} placeholder={t("Search by code or name")} /></Field>}
          <Field label={t("Name")}><input autoComplete="name" required value={f.name} onChange={set("name")} autoFocus /></Field>
          <Field label={t("E-mail")}><input type="email" autoComplete="username" required value={f.email} onChange={set("email")} /></Field>
          {opt?.verify && <div className="row2">
            <Field label={t("Phone")}><input type="tel" autoComplete="tel" value={f.phone} onChange={set("phone")} /></Field>
            <Field label={t("Position")}><input autoComplete="organization-title" value={f.position} onChange={set("position")} /></Field>
          </div>}
          <Field label={t("Password")}><input type="password" autoComplete="new-password" required minLength={min} value={pw} onChange={(x) => setPw(x.target.value)} /></Field>
          <Field label={t("Password again")}><input type="password" autoComplete="new-password" required value={again} onChange={(x) => setAgain(x.target.value)} /></Field>
          {!!again && pw !== again && <div className="ferr">{t("The passwords are not the same")}</div>}
          <Err e={e} />
          <button className="btn login-go" disabled={busy || !ready}>{t("Create account")}</button>
          <div className="small login-alt">{t("Have an account?")} <Link href="/login">{t("Sign in")}</Link></div>
        </form>
      )}
    </div>
  );
}
