"use client";
// Sign-in security: second factor, sessions, password policy, proxies.
import { t } from "@/lib/i18n";
import { useEffect, useState } from "react";
import { api, Security } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { say } from "@/lib/say";
import { Err, Field, Page } from "@/components/ui";
import { roleOptions } from "@/lib/rolenames";

const MFA = [{ value: "off", label: "Off" }, { value: "optional", label: "Optional" }, { value: "required", label: "Required" }];
const CLASSES = [0, 1, 2, 3, 4].map((n) => ({ value: String(n), label: n ? `${n} of 4` : "None" }));

export default function SecurityPage() {
  const { data, error } = useLoad(() => api.get<Security>("/api/security-settings"));
  const { data: roleNames } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const [s, setS] = useState<Security>();
  const { data: gen, setData: setGen } = useLoad(() => api.get<{ soloPublish?: boolean }>("/api/settings"));
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => { if (data) setS(data); }, [data]);
  if (!s) return <Page title={t("Sign-in security")}><Err e={error} /></Page>;
  const num = (v: string) => Math.max(0, Number(v.replace(/\D/g, "")) || 0);
  const pw = s.password ?? {};
  const setPw = (p: Partial<typeof pw>) => setS({ ...s, password: { ...pw, ...p } });
  const save = () => api.put<Security>("/api/security-settings", s).then((x) => { setS(x); setMsg(t("Saved")); setE(undefined); }).catch((x) => setE(say(x.message)));
  return (
    <Page title={t("Sign-in security")} actions={<button className="btn" onClick={save}>{t("Save")}</button>}>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      <div className="pf">
      <section className="card narrow">
        <h3>{t("Second factor")}</h3>
        <Field label={t("Second factor")}><Dropdown options={MFA.map((m) => ({ ...m, label: t(m.label) }))} value={s.mfa ?? "off"} onChange={(v) => setS({ ...s, mfa: v })} /></Field>
        {s.mfa === "required" && <Field label={t("Required for roles (empty = everyone)")}><Dropdown multiple allowCustom options={roleOptions([...(roleNames ?? []), ...(s.mfaRoles ?? [])])} value={s.mfaRoles ?? []} onChange={(v: any) => setS({ ...s, mfaRoles: v })} placeholder={t("Everyone")} /></Field>}
        {s.mfa !== "off" && <button type="button" className="fb-toggle" onClick={() => setS({ ...s, emailCode: !s.emailCode })}><span>{t("Codes by e-mail")}</span><i className={s.emailCode ? "on" : ""} /></button>}
        {s.mfa === "required" && <button type="button" className="fb-toggle" onClick={() => setS({ ...s, trustProviderMfa: !s.trustProviderMfa })}><span>{t("Accept single sign-on without proof of a second factor")}</span><i className={s.trustProviderMfa ? "on" : ""} /></button>}
      </section>
      <section className="card narrow">
        <h3>{t("Sessions")}</h3>
        <div className="row2">
          <Field label={t("Idle timeout (minutes)")}><input inputMode="numeric" value={s.idleMinutes ?? ""} onChange={(x) => setS({ ...s, idleMinutes: num(x.target.value) })} /></Field>
          <Field label={t("Wrong tries until an account is locked")} hint={t("3 to 10, usually 5")}><input inputMode="numeric" value={s.lockAfter ?? ""} onChange={(x) => setS({ ...s, lockAfter: num(x.target.value) })} /></Field>
          <Field label={t("Locked for (minutes)")} hint={t("5 to 1440, usually 15")}><input inputMode="numeric" value={s.lockMinutes ?? ""} onChange={(x) => setS({ ...s, lockMinutes: num(x.target.value) })} /></Field>
          <Field label={t("Session lifetime (hours)")}><input inputMode="numeric" value={s.sessionHours ?? ""} onChange={(x) => setS({ ...s, sessionHours: num(x.target.value) })} /></Field>
        </div>
        <Field label={t("Keep the sign-in log (days)")} hint={t("At least 90 days, as the Computer Crime Act asks. Usually 365.")}><input inputMode="numeric" value={s.signInDays ?? ""} onChange={(x) => setS({ ...s, signInDays: num(x.target.value) })} /></Field>
        <Field label={t("Keep computer traffic data (days)")} hint={t("From 90 days, as the law asks, up to 730 when an officer asks for longer.")}><input inputMode="numeric" placeholder="90" value={s.trafficDays ?? ""} onChange={(x) => setS({ ...s, trafficDays: num(x.target.value) })} /></Field>
      </section>
      <section className="card narrow">
        <h3>{t("Password policy")}</h3>
        <div className="row2">
          <Field label={t("Minimum length")}><input inputMode="numeric" value={pw.minLength ?? ""} onChange={(x) => setPw({ minLength: num(x.target.value) })} /></Field>
          <Field label={t("Character classes")}><Dropdown options={CLASSES.map((c) => ({ ...c, label: t(c.label) }))} value={String(pw.classes ?? 0)} onChange={(v) => setPw({ classes: Number(v) })} /></Field>
          <Field label={t("Earlier passwords not reused")}><input inputMode="numeric" value={pw.history ?? ""} placeholder="0" onChange={(x) => setPw({ history: num(x.target.value) })} /></Field>
          <Field label={t("Expires after (days)")}><input inputMode="numeric" value={pw.expiryDays ?? ""} placeholder={t("Never")} onChange={(x) => setPw({ expiryDays: num(x.target.value) })} /></Field>
        </div>
      </section>
      <section className="card narrow">
        <h3>{t("Publishing apps")}</h3>
        <button type="button" className="fb-toggle" aria-pressed={!!gen?.soloPublish} onClick={() => api.put<{ soloPublish?: boolean }>("/api/settings", { soloPublish: !gen?.soloPublish }).then((x) => { setGen(x); setMsg(t("Saved")); setE(undefined); }).catch((x) => setE(x.message))}><span>{t("One person may ask for a release and approve it")}</span><i className={gen?.soloPublish ? "on" : ""} /></button>
        <div className="small muted">{t("For small teams. The audit log and the list of releases show that nobody else looked at it.")}</div>
      </section>
      <section className="card narrow">
        <h3>{t("Network")}</h3>
        <Field label={t("Trusted proxies (address or CIDR)")}><Dropdown multiple allowCustom options={(s.trustedProxies ?? []).map((x) => ({ value: x, label: x }))} value={s.trustedProxies ?? []} onChange={(v: any) => setS({ ...s, trustedProxies: v })} placeholder="10.0.0.0/8" /></Field>
      </section>
      </div>
    </Page>
  );
}
