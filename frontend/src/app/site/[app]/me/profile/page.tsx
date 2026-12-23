"use client";
// The account of a person: name, password, second step, and what is kept of them.
import { useState } from "react";
import MfaSetup from "@/components/MfaSetup";
import { SitePage } from "@/components/site/parts";
import { PasswordForm, SignInForm } from "@/components/site/SignForms";
import { Err, Field } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { ASKS, kindText, type Matter, type MyData } from "@/lib/privacy";
import { mySite, useVisitor } from "@/lib/site";
import { date } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { useDialog } from "@lowcode/ui/useDialog";

export default function Profile() {
  const v = useVisitor(), dlg = useDialog();
  const { data, error, reload } = useLoad(async () => (v ? api.get<MyData>("/api/my/data") : undefined), [v?.id]);
  const { data: asked, reload: again } = useLoad(async () => (v ? api.get<Matter[]>("/api/my/requests") : []), [v?.id]);
  const [name, setName] = useState<string>(), [pw, setPw] = useState(false), [ask, setAsk] = useState<{ kind: string; text: string }>(), [e, setE] = useState<string>(), [msg, setMsg] = useState<string>();
  const run = (p: Promise<unknown>, said: string) => p.then(() => { setE(undefined); setMsg(said); }).catch((x) => { setMsg(undefined); setE(say(x.message)); });
  const change = async (c: MyData["consents"][number]) => {
    if (c.given && !(await dlg.confirm(t("Take your consent back?"), { ok: t("Take it back"), danger: c.then === "erase" }))) return;
    run(api.post(`/api/my/consents/${c.purpose}`, { app: c.app ?? "", given: !c.given }).then(reload), t("Saved"));
  };
  if (v === undefined) return null;
  if (!v) return <SitePage title={t("My account")} narrow><SignInForm onDone={() => {}} /></SitePage>;
  return <SitePage title={t("My account")} back={{ href: "/me", label: t("My requests") }} narrow>{dlg.node}<Err e={e ?? error} />{msg && <div className="ok" role="status">{msg}</div>}
    <section><h2>{t("Who I am")}</h2><dl className="st-dl"><dt>{t("Name")}</dt><dd>{name === undefined ? <>{v.name} <button type="button" className="link" onClick={() => setName(v.name)}>{t("Change")}</button></>
        : <form className="st-acts" onSubmit={(x) => { x.preventDefault(); run(mySite.rename(name.trim()).then(() => setName(undefined)), t("Saved")); }}><input aria-label={t("Name")} autoComplete="name" autoFocus required maxLength={200} value={name} onChange={(x) => setName(x.target.value)} /><button className="btn">{t("Save")}</button><button type="button" className="btn-o" onClick={() => setName(undefined)}>{t("Cancel")}</button></form>}</dd>{data?.person.email && <><dt>{t("E-mail")}</dt><dd>{data.person.email}</dd></>}</dl></section>
    <section><h2>{t("Password")}</h2>{pw ? <PasswordForm onCancel={() => setPw(false)} onDone={() => { setPw(false); setMsg(t("The new password is saved")); }} /> : <button type="button" className="btn-o" onClick={() => setPw(true)}>{t("Change the password")}</button>}</section>
    <section><details className="st-fold"><summary>{t("A second step when signing in")}</summary><p>{t("A code from your phone besides the password, so that nobody else gets in.")}</p><MfaSetup /></details></section>
    <section><h2>{t("My personal data")}</h2><p>{t("You may see what is kept of you, have it put right, or ask for it to be erased.")}</p>
      {data?.consents.map((c) => <div key={`${c.app}${c.purpose}`} className="st-cons"><Toggle label={tx(c.name) || c.purpose} on={c.given} set={() => change(c)} /><p>{c.text}</p></div>)}
      {asked?.map((m) => <div key={m.id} className="st-cons"><b>{t(kindText(m.kind))}</b><p>{m.text}</p>{(m.steps ?? []).map((x, i) => <p key={i} className="pv-a">{x.text} <small>{date(x.at)}</small></p>)}<small>{m.state === "open" ? `${t("Answer by")} ${date(m.dueAt)}` : t(m.state === "done" ? "Done" : "Refused")}</small></div>)}
      {ask ? <form className="st-form" onSubmit={(x) => { x.preventDefault(); run(api.post("/api/my/requests", ask).then(() => { setAsk(undefined); again(); }), t("Sent. You get an answer within 30 days.")); }}>
        <Field label={t("What do you ask for?")}><Dropdown options={ASKS.map(([value, l]) => ({ value, label: t(l) }))} value={ask.kind} onChange={(k) => k && setAsk({ ...ask, kind: k })} /></Field>
        <Field label={t("In a few words")}><textarea rows={3} required value={ask.text} onChange={(x) => setAsk({ ...ask, text: x.target.value })} /></Field>
        <div className="st-acts"><button className="btn">{t("Send")}</button><button type="button" className="btn-o" onClick={() => setAsk(undefined)}>{t("Cancel")}</button></div></form>
        : <div className="st-acts"><button type="button" className="btn-o" onClick={() => setAsk({ kind: "access", text: "" })}>{t("Ask about my data")}</button><button type="button" className="btn-o" onClick={() => run(api.download("/api/my/data/copy"), "")}>{t("Get a copy")}</button></div>}</section>
  </SitePage>;
}
