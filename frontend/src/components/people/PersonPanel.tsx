"use client";
// One person: contact details, roles and the account, and what they can open
// with the reason for it.
import { useEffect, useState } from "react";
import { api, Organization } from "@/lib/api";
import { date, dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { orgPath } from "@/lib/orgtree";
import { changed, NEEDS, ownRoles, PeopleChoices, PersonView, RIGHTS, STATES } from "@/lib/persons";
import { say } from "@/lib/say";
import { useLoad } from "@lowcode/core/useLoad";
import { useDialog } from "@lowcode/ui/useDialog";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "@/components/ui";
import PersonAccess from "./PersonAccess";
import { roleOptions } from "@/lib/rolenames";
import { roleText } from "@/lib/app";

type Form = { name: string; position: string; phone: string; email: string; organization: string; userType: string; roles: string[]; skills: string[]; capacity: number; attributes: Record<string, string>; active: boolean; until: string };
const formOf = (u: PersonView): Form => ({ name: u.name, position: u.position ?? "", phone: u.phone ?? "", email: u.email ?? "", organization: u.organization ?? "", userType: u.userType ?? "",
  roles: ownRoles(u.roles), skills: u.skills ?? [], capacity: u.capacity ?? 0, attributes: u.attributes ?? {}, active: u.active, until: u.until ?? "" });

export default function PersonPanel({ id, orgs, choices, onClose, onSaved }: { id: string; orgs: Organization[]; choices: PeopleChoices; onClose: () => void; onSaved: (m: string) => void }) {
  const path = `/api/people/${encodeURIComponent(id)}`, acc = `/api/users/${encodeURIComponent(id)}`;
  const { data: u, error, reload } = useLoad(() => api.get<PersonView>(path), [id]);
  const [tab, setTab] = useState<"details" | "account" | "access">("details");
  const [f, setF] = useState<Form>();
  const [pw, setPw] = useState("");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  useEffect(() => { if (u) setF(formOf(u)); }, [u]);
  const ch = (p: Partial<Form>) => { setF((x) => ({ ...x!, ...p })); setMsg(undefined); };
  const diff = u && f ? changed(formOf(u), f) : {};
  const dirty = Object.keys(diff).length > 0;
  const fail = (x: any) => { setE(say(x.message)); setMsg(undefined); };
  const ok = (m: string) => { setMsg(m); setE(undefined); reload(); };
  // attributes that were emptied are sent as empty, else they would stay
  const save = () => api.put(path, "attributes" in diff ? { ...diff, attributes: { ...Object.fromEntries(Object.keys(u!.attributes ?? {}).map((k) => [k, ""])), ...f!.attributes } } : diff)
    .then(() => { ok(t("Saved")); onSaved(`${f!.name}: ${t("Saved")}`); }).catch(fail);
  const confirmUnit = () => api.put(path, { organization: u!.organization }).then(() => { ok(t("Saved")); onSaved(`${u!.name}: ${t("Saved")}`); }).catch(fail);
  const close = async () => { if (!dirty || await dlg.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true })) onClose(); };
  const ask = async (title: string, yes: string, call: () => Promise<unknown>, said: string) => { if (await dlg.confirm(title, { ok: yes, danger: true })) call().then(() => ok(said)).catch(fail); };
  if (!u || !f) return <Modal title={t("User")} onClose={onClose}><Err e={error} /></Modal>;
  const rights = (u.roles ?? []).filter((r) => RIGHTS[r]).map((r) => t(RIGHTS[r]));
  return <Modal sheet title={u.name || u.id} onClose={close} footer={<>
    <button className="btn-s" onClick={close}>{t("Close")}</button>{tab !== "access" && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}</>}>
    {dlg.node}
    <div className="tabs">{([["details", t("Details and roles")], ["account", t("Account")], ["access", t("What they can open")]] as const).map(([k, l]) => <button key={k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{l}</button>)}</div>
    <Err e={e} />{msg && <div className="ok" role="status">{msg}</div>}
    {!!u.needs?.length && tab !== "access" && <div className="warn">{u.needs.map((n) => t(NEEDS[n] ?? n)).join(", ")}</div>}
    {tab === "details" && <>
      <div className="row2">
        <Field label={t("Name")}><input value={f.name} onChange={(x) => ch({ name: x.target.value })} /></Field>
        <Field label={t("Position")}><input value={f.position} onChange={(x) => ch({ position: x.target.value })} /></Field>
        <Field label={t("Phone")}><input inputMode="tel" value={f.phone} onChange={(x) => ch({ phone: x.target.value })} /></Field>
        <Field label={t("E-mail for messages")} hint={u.signIn ? `${t("They still sign in with")} ${u.signIn}` : undefined}><input type="email" value={f.email} onChange={(x) => ch({ email: x.target.value })} /></Field>
        {!!orgs.length && <div><Field label={t("Organisation")}><Dropdown value={f.organization} placeholder="—" onChange={(v) => ch({ organization: v })} options={[{ value: "", label: t("Without an organisation") }, ...orgs.map((o) => ({ value: o.code, label: o.name, hint: orgPath(orgs, o.code) || o.code }))]} /></Field>
          {u.orgSelf && f.organization === (u.organization ?? "") && <div className="small muted">{t("Chosen by the person, not confirmed")} <button type="button" className="link" disabled={dirty} onClick={confirmUnit}>{t("Confirm")}</button></div>}</div>}
        {!!choices.types.length && <Field label={t("User type")}><Dropdown value={f.userType} placeholder="—" onChange={(v) => ch({ userType: v })} options={[{ value: "", label: "—" }, ...choices.types.map((x) => ({ value: x.key, label: x.label }))]} /></Field>}
        {choices.attrs.map((a) => <Field key={a.key} label={a.label}>{a.options?.length
          ? <Dropdown value={f.attributes[a.key] ?? ""} placeholder="—" onChange={(v) => ch({ attributes: { ...f.attributes, [a.key]: v } })} options={[{ value: "", label: "—" }, ...a.options.map((o) => ({ value: o, label: o }))]} />
          : <input value={f.attributes[a.key] ?? ""} onChange={(x) => ch({ attributes: { ...f.attributes, [a.key]: x.target.value } })} />}</Field>)}
      </div>
      {choices.local ? <Field label={t("Roles")}><Dropdown multiple allowCustom value={f.roles} onChange={(v: string[]) => ch({ roles: v })} options={roleOptions([...choices.roles, ...f.roles])} placeholder={t("Has no role")} /></Field>
        : <p className="small">{t("Roles")}: {f.roles.map(roleText).join(", ") || "-"} <span className="muted">({t("they come from the sign-in provider")})</span></p>}
      {!!rights.length && <p className="small muted">{t("System rights")}: {rights.join(", ")}</p>}
      <div className="row2">
        <Field label={t("Skills")}><Dropdown multiple allowCustom value={f.skills} onChange={(v: string[]) => ch({ skills: v })} options={f.skills.map((x) => ({ value: x, label: x }))} placeholder="—" /></Field>
        <Field label={t("Most open work at once")}><input inputMode="numeric" value={f.capacity || ""} placeholder={t("No limit")} onChange={(x) => ch({ capacity: Number(x.target.value.replace(/\D/g, "")) || 0 })} /></Field>
      </div>
    </>}
    {tab === "account" && <>
      <dl className="kv pp-kv">
        <dt>{t("Status")}</dt><dd>{t(STATES[u.state])}</dd>
        {u.signIn && <><dt>{t("Signs in with")}</dt><dd>{u.signIn}</dd></>}
        <dt>{t("Last seen")}</dt><dd>{u.lastSeen && !u.lastSeen.startsWith("0001") ? dt(u.lastSeen) : t("never")}</dd>
        {choices.local && <><dt>{t("Second factor")}</dt><dd>{u.second ? t("Set up") : t("Not set up")}</dd></>}
        {u.locked && <><dt>{t("Locked until")}</dt><dd>{dt(u.locked)}</dd></>}
        <dt>{t("Open work")}</dt><dd>{u.openWork}</dd>
        {u.ooo?.delegate && <><dt>{t("Away / delegate")}</dt><dd>{u.ooo.delegate}{u.ooo.to ? ` (${date(u.ooo.to)})` : ""}</dd></>}
      </dl>
      {u.lastAdmin ? <p className="warn">{t("This is the only administrator without an end date. The account cannot be switched off or ended, and keeps its role.")}</p> : <>
        <label className="ig-ev"><input type="checkbox" checked={f.active} onChange={(x) => ch({ active: x.target.checked })} />{t("The account is switched on")}</label>
        <Field label={t("Last day of the account")} hint={t("Empty = no end")}><DateInput value={f.until} onChange={(v) => ch({ until: v })} /></Field></>}
      {choices.local && <div className="pp-acts">
        {choices.mail && <button className="btn-s" disabled={dirty} onClick={() => ask(`${t("Send a link to choose a password to")} ${u.signIn || u.id}?`, t("Send"), () => api.post(`${path}/invite`), t("The link was sent"))}>{t("Send a link to choose a password")}</button>}
        <button className="btn-s" onClick={() => ask(`${t("Reset the second factor of")} ${u.name || u.id}?`, t("Reset"), () => api.post(`${acc}/mfa-reset`), t("Second factor reset"))}>{t("Reset second factor")}</button>
        <button className="btn-s" onClick={() => ask(`${t("Untie the single sign-on account of")} ${u.name || u.id}?`, t("Untie"), () => api.post(`${acc}/external-reset`), t("single sign-on account untied"))}>{t("Untie single sign-on")}</button>
        <div className="pw-set"><input type="password" autoComplete="new-password" aria-label={t("Temporary password")} placeholder={t("Temporary password")} value={pw} onChange={(x) => setPw(x.target.value)} />
          <button className="btn-s" disabled={pw.length < 8} onClick={() => api.put(`${acc}/password`, { password: pw, temporary: true }).then(() => { setPw(""); ok(t("password set; it must be changed at the next sign-in")); }).catch(fail)}>{t("Set")}</button></div>
      </div>}
    </>}
    {tab === "access" && <PersonAccess path={`${path}/access`} name={u.name || u.id} />}
  </Modal>;
}
