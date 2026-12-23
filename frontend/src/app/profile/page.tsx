"use client";
// My profile: e-mail for notifications and out-of-office delegation.
import { useEffect, useRef, useState } from "react";
import { api, UserProfile } from "@/lib/api";
import { fromLocal, toLocal } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import Face from "@/components/Person";
import { roleWords } from "@/lib/words";
import { Err, Field, Page } from "@/components/ui";
import { authConfig } from "@/lib/localAuth";
import ChangePassword from "@/components/ChangePassword";
import MfaSetup from "@/components/MfaSetup";
import { useInstall } from "@/lib/install";
import { Look, myLook, setMyLook, useTheme } from "@lowcode/look/theme";
import { personLabel } from "@lowcode/core/people";

export default function Profile() {
  const { data } = useLoad(() => api.get<UserProfile>("/api/me/profile"));
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users"));
  const [u, setU] = useState<UserProfile>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [local, setLocal] = useState(false);
  const [pwOk, setPwOk] = useState(false);
  useEffect(() => { if (data) setU(data); }, [data]);
  useEffect(() => { authConfig().then((c) => setLocal(c.mode === "local")); }, []);
  // the link sent to a new address opens this page: confirm it once
  const confirmed = useRef(false);
  useEffect(() => {
    const token = new URLSearchParams(location.search).get("email");
    if (!token || !u || confirmed.current) return;
    confirmed.current = true;
    history.replaceState(null, "", location.pathname);
    api.post<UserProfile>("/api/me/email/confirm", { token }).then((x) => { setU(x); setMsg(t("E-mail address confirmed")); }).catch((x) => setE(x.message));
  }, [u]);
  if (!u) return null;
  const away = !!u.ooo?.delegate, roles = u.roles.map(roleWords).filter(Boolean);
  const save = () => api.put<UserProfile>("/api/me/profile", u).then((x) => { setU(x); setMsg(x.pendingEmail ? t("Saved. Open the link sent to the new address to start using it") : t("Saved")); setE(undefined); }).catch((x) => setE(x.message));
  return (
    <Page title={t("My profile")} actions={<button className="btn" onClick={save}>{t("Save")}</button>}>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      <div className="pf">
      <section className="card narrow">
        <div className="pf-me"><Face name={u.name} size={56} /><div><h2>{u.name}</h2>{u.organization && <div>{u.organization}</div>}{roles.length > 0 && <div className="small muted">{roles.join(", ")}</div>}<div className="small muted">{t("Signs in as")} {u.id}</div></div></div>
        <Field label={t("E-mail for notifications")}><input type="email" value={u.email ?? ""} onChange={(x) => setU({ ...u, email: x.target.value })} />
          {u.pendingEmail && <div className="small muted">{t("Waiting for confirmation:")} {u.pendingEmail}</div>}</Field>
      </section>
      {local && <section className="card narrow mt pw-card">
        <h3>{t("Password")}</h3>
        {pwOk ? <div className="ok">{t("Password changed")}</div> : <ChangePassword onDone={() => setPwOk(true)} />}
      </section>}
      {local && <section className="card narrow mt">
        <h3>{t("Second factor")}</h3>
        <MfaSetup />
      </section>}
      <MyLook />
      <section className="card narrow mt">
        <h3>{t("Out of office")}</h3>
        <div className="fld">
          <button className={"toggle" + (away ? " on" : "")} onClick={() => setU({ ...u, ooo: away ? undefined : { delegate: "" } })}><span className="toggle-track"><span className="toggle-knob" /></span>{away ? t("On") : t("Off")}</button>
        </div>
        {u.ooo && <>
          <Field label={t("Delegate new work to")}><Dropdown options={(users ?? []).filter((x) => x.id !== u.id).map((x) => ({ value: x.id, label: personLabel(x), hint: x.organization }))} value={u.ooo.delegate} onChange={(v) => setU({ ...u, ooo: { ...u.ooo, delegate: v } })} /></Field>
          <div className="row2">
            <Field label={t("From")}><input type="datetime-local" value={toLocal(u.ooo.from)} onChange={(x) => setU({ ...u, ooo: { ...u.ooo, from: fromLocal(x.target.value) } })} /></Field>
            <Field label={t("To")}><input type="datetime-local" value={toLocal(u.ooo.to)} onChange={(x) => setU({ ...u, ooo: { ...u.ooo, to: fromLocal(x.target.value) } })} /></Field>
          </div>
        </>}
      </section>
      </div>
    </Page>
  );
}

/** Text size and light/dark for this person, on this device; counts at once. */
function MyLook() {
  useTheme();
  const l = myLook();
  const seg = <K extends keyof Look>(k: K, all: [Look[K], string][]) => <div className="fb-seg">{all.map(([v, x]) => <button key={x} aria-pressed={l[k] === v} className={l[k] === v ? "on" : ""} onClick={() => setMyLook({ ...l, [k]: v })}>{t(x)}</button>)}</div>;
  return <section className="card narrow mt">
    <h3>{t("Display on this device")}</h3>
    <div className="fld"><span className="fld-l">{t("Text size")}</span>{seg("size", [[undefined, "Normal"], [110, "Large"], [125, "Largest"]])}</div>
    <div className="fld"><span className="fld-l">{t("Appearance")}</span>{seg("mode", [[undefined, "As the organisation"], ["light", "Light"], ["dark", "Dark"], ["system", "Follow device"]])}</div>
  </section>;
}
