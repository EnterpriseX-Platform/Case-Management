"use client";
// Users (registered on first sign-in), their skills, capacity and absence,
// and work queues with members and supervisors.
import { slugKey } from "@/lib/keys";
import { useEffect, useState } from "react";
import { api, Organization, Queue, SignUpSettings, UserAttribute, UserProfile, UserType } from "@/lib/api";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useDialog } from "@/components/useDialog";
import { useLoad } from "@/lib/useLoad";
import Dropdown from "@/components/Dropdown";
import { Err, Field } from "@/components/ui";
import { Page } from "@/components/ui";
import { authConfig } from "@/lib/localAuth";

const RIGHTS: Record<string, string> = { "cm:admin": "Administrator", "cm:supervisor": "Supervisor", "cm:designer": "App designer", "cm:approver": "Version approver", "cm:orgadmin": "Organisation administrator", "cm:auditor": "Auditor" };
// System rights held directly (shown read-only; kept when the row is saved).
const rightsOf = (u: UserProfile) => (u.roles ?? []).filter((r) => RIGHTS[r]).map((r) => t(RIGHTS[r])).join(", ");

export default function UsersQueues() {
  const { data: users, reload: reloadU } = useLoad(() => api.get<UserProfile[]>("/api/users"));
  const { data: queues, reload: reloadQ } = useLoad(() => api.get<Queue[]>("/api/queues"));
  const [tab, setTab] = useState<"users" | "queues" | "attributes" | "signin">("users");
  const [local, setLocal] = useState(false);
  const [pwFor, setPwFor] = useState<string | null>(null);
  const [pw, setPw] = useState("");
  useEffect(() => { authConfig().then((c) => setLocal(c.mode === "local")); }, []);
  const dlg = useDialog();
  const [edit, setEditRaw] = useState<Record<string, UserProfile>>({});
  const [dirty, setDirty] = useState<Set<string>>(new Set());
  const setEdit = (next: Record<string, UserProfile>) => {
    const changed = Object.keys(next).filter((k) => next[k] !== edit[k]);
    setEditRaw(next);
    if (changed.length) setDirty(new Set([...Array.from(dirty), ...changed]));
  };
  const [q, setQ] = useState<Queue | null>(null);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  useEffect(() => { if (users) { setEditRaw(Object.fromEntries((users ?? []).map((u) => [u.id, u]))); setDirty(new Set()); } }, [users]);
  const uo = (users ?? []).map((u) => ({ value: u.id, label: u.name || u.id, hint: u.id }));
  const roles = Array.from(new Set((users ?? []).flatMap((u) => u.roles ?? []).filter((r) => !r.startsWith("cm:")))).map((r) => ({ value: r, label: r }));
  const allSkills = Array.from(new Set((users ?? []).flatMap((u) => u.skills ?? []))).map((r) => ({ value: r, label: r }));
  const { data: attrs, reload: reloadA } = useLoad(() => api.get<UserAttribute[]>("/api/user-attributes").catch(() => [] as UserAttribute[]));
  const valuesOf = (a: UserAttribute) => (a.options?.length ? a.options : Array.from(new Set((users ?? []).map((u) => u.attributes?.[a.key] ?? "").filter(Boolean))).sort()).map((r) => ({ value: r, label: r }));
  const { data: orgs } = useLoad(() => api.get<Organization[]>("/api/organizations").catch(() => [] as Organization[]));
  const orgOpts = (orgs ?? []).map((o) => ({ value: o.code, label: o.name, hint: o.code }));
  const ok = (m: string) => { setMsg(m); setE(undefined); };
  const saveUsers = async () => {
    try {
      for (const id of Array.from(dirty)) await api.put(`/api/users/${encodeURIComponent(id)}`, edit[id]);
      ok(t("Saved")); reloadU();
    } catch (x: any) { setE(x.message); }
  };
  const saveQueue = () => q && api.put(`/api/queues/${q.key}`, q).then(() => { ok(t("Saved")); setQ(null); reloadQ(); }).catch((x) => setE(x.message));
  return (
    <Page title={t("Users & queues")}>
      {dlg.node}
      <div className="tabs">
        <button className={tab === "users" ? "on" : ""} onClick={() => setTab("users")}>{t("Users")} ({users?.length ?? 0})</button>
        <button className={tab === "queues" ? "on" : ""} onClick={() => setTab("queues")}>{t("Queues")} ({queues?.length ?? 0})</button>
        <button className={tab === "attributes" ? "on" : ""} onClick={() => setTab("attributes")}>{t("Attributes")} ({attrs?.length ?? 0})</button>
        {local && <button className={tab === "signin" ? "on" : ""} onClick={() => setTab("signin")}>{t("Sign-in")}</button>}
      </div>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      {tab === "users" && (<>
        <div className="bar" style={{ marginTop: 0, marginBottom: 16 }}><button className="btn" disabled={!dirty.size} onClick={saveUsers}>{dirty.size ? `${t("Save changes")} (${dirty.size})` : t("Save changes")}</button></div>
        <div className="tbl-fit"><table className="tbl map">
          <thead><tr><th>{t("User")}</th><th>{t("Roles")}</th>{orgOpts.length > 0 && <th>{t("Organisation")}</th>}{(attrs ?? []).map((a) => <th key={a.key}>{a.label}</th>)}<th>{t("Skills")}</th><th>{t("Capacity")}</th><th>{t("Active")}</th><th>{t("Away / delegate")}</th><th>{t("Last seen")}</th></tr></thead>
          <tbody>
            {Object.values(edit).map((u) => (
              <tr key={u.id}>
                <td>{u.name}<div className="small muted mono">{u.id}</div>
                  {local && <button className="link small" onClick={() => { setPwFor(pwFor === u.id ? null : u.id); setPw(""); }}>{t("Set password")}</button>}
                  {local && <button className="link small" onClick={async () => (await dlg.confirm(`${t("Reset the second factor of")} ${u.name || u.id}?`, { ok: t("Reset"), danger: true })) && api.post(`/api/users/${encodeURIComponent(u.id)}/mfa-reset`).then(() => ok(`${u.id}: ${t("second factor reset")}`)).catch((x) => setE(x.message))}>{t("Reset second factor")}</button>}
                  {local && <button className="link small" onClick={async () => (await dlg.confirm(`${t("Untie the single sign-on account of")} ${u.name || u.id}?`, { ok: t("Untie"), danger: true })) && api.post(`/api/users/${encodeURIComponent(u.id)}/external-reset`).then(() => ok(`${u.id}: ${t("single sign-on account untied")}`)).catch((x) => setE(x.message))}>{t("Untie single sign-on")}</button>}
                  {pwFor === u.id && <span className="pw-set"><input type="password" autoComplete="new-password" placeholder={t("Temporary password")} value={pw} onChange={(x) => setPw(x.target.value)} />
                    <button className="btn-s" disabled={pw.length < 8} onClick={() => api.put(`/api/users/${encodeURIComponent(u.id)}/password`, { password: pw, temporary: true }).then(() => { ok(`${u.id}: ${t("password set; it must be changed at the next sign-in")}`); setPwFor(null); setPw(""); }).catch((x) => setE(x.message))}>{t("Set")}</button></span>}</td>
                <td>{rightsOf(u) && <div className="small muted">{rightsOf(u)}</div>}{local ? <Dropdown multiple allowCustom options={roles} value={(u.roles ?? []).filter((r) => !r.startsWith("cm:"))} onChange={(v) => setEdit({ ...edit, [u.id]: { ...u, roles: v } })} placeholder="—" /> : <span className="small">{(u.roles ?? []).filter((r) => !r.startsWith("cm:")).join(", ")}</span>}</td>
                {orgOpts.length > 0 && <td><Dropdown options={orgOpts} value={u.organization ?? ""} placeholder="—" onChange={(v) => setEdit({ ...edit, [u.id]: { ...u, organization: v } })} /></td>}
                {(attrs ?? []).map((a) => (
                  <td key={a.key}><Dropdown allowCustom={!a.options?.length} options={valuesOf(a)} value={u.attributes?.[a.key] ?? ""} placeholder="—"
                    onChange={(v) => setEdit({ ...edit, [u.id]: { ...u, attributes: { ...(u.attributes ?? {}), [a.key]: v } } })} /></td>
                ))}
                <td><Dropdown multiple allowCustom options={allSkills} value={u.skills ?? []} onChange={(v) => setEdit({ ...edit, [u.id]: { ...u, skills: v } })} placeholder="—" /></td>
                <td><input className="sm" inputMode="numeric" value={u.capacity || ""} placeholder="∞" onChange={(x) => setEdit({ ...edit, [u.id]: { ...u, capacity: Number(x.target.value) || 0 } })} /></td>
                <td><button className={"check" + (u.active ? " on" : "")} onClick={() => setEdit({ ...edit, [u.id]: { ...u, active: !u.active } })}>{u.active ? "✓" : ""}</button></td>
                <td className="small">{u.ooo?.delegate ? `→ ${u.ooo.delegate}${u.ooo.to ? ` (${dt(u.ooo.to)})` : ""}` : "-"}</td>
                <td className="small">{dt(u.lastSeen)}</td>
              </tr>
            ))}
          </tbody>
        </table></div>
      </>)}
      {tab === "signin" && <SignInSettings roles={roles.map((r) => r.value)} onSaved={(m) => { ok(m); reloadU(); }} onError={setE} />}
      {tab === "attributes" && <AttributesEditor attrs={attrs ?? []} onSaved={() => { ok(t("Saved")); reloadA(); }} onError={setE} />}
      {tab === "queues" && (
        <>
          <div className="bar" style={{ marginTop: 0, marginBottom: 16 }}><button className="btn" onClick={() => setQ({ key: "", name: "", members: [], roles: [], supervisors: [] })}>{t("New queue")}</button></div>
          {q && (
            <section className="card">
              <div className="row3">
                <Field label={t("Name")}><input value={q.name} onChange={(x) => setQ({ ...q, name: x.target.value, key: q.key || slugKey(x.target.value, "queue") })} /></Field>
                <Field label={t("Key")}><input className="mono" value={q.key} onChange={(x) => setQ({ ...q, key: x.target.value.toLowerCase() })} /></Field>
                <Field label={t("Members by role")}><Dropdown multiple allowCustom options={roles} value={q.roles ?? []} onChange={(v) => setQ({ ...q, roles: v })} placeholder="—" /></Field>
                <Field label={t("Members")}><Dropdown multiple options={uo} value={q.members ?? []} onChange={(v) => setQ({ ...q, members: v })} placeholder="—" /></Field>
                <Field label={t("Supervisors")}><Dropdown multiple options={uo} value={q.supervisors ?? []} onChange={(v) => setQ({ ...q, supervisors: v })} placeholder="—" /></Field>
              </div>
              <div className="bar"><button className="btn" disabled={!q.key || !q.name} onClick={saveQueue}>{t("Save")}</button><button className="link" onClick={() => setQ(null)}>{t("Cancel")}</button></div>
            </section>
          )}
          <table className="tbl mt">
            <thead><tr><th>{t("Queue")}</th><th>{t("Members by role")}</th><th>{t("Members")}</th><th>{t("Supervisors")}</th><th /></tr></thead>
            <tbody>{(queues ?? []).map((x) => (
              <tr key={x.key}>
                <td>{x.name}<div className="small muted mono">{x.key}</div></td>
                <td className="small">{(x.roles ?? []).join(", ") || "-"}</td>
                <td className="small">{(x.members ?? []).join(", ") || "-"}</td>
                <td className="small">{(x.supervisors ?? []).join(", ") || "-"}</td>
                <td className="nw"><button className="link" onClick={() => setQ(x)}>{t("Edit")}</button>
                  <button className="link danger" onClick={async () => (await dlg.confirm(t("Delete queue?"), { ok: t("Remove"), danger: true })) && api.del(`/api/queues/${x.key}`).then(reloadQ).catch((y) => setE(y.message))}>{t("Remove")}</button></td>
              </tr>
            ))}</tbody>
          </table>
        </>
      )}
    </Page>
  );
}

// Person attributes this organisation keeps (department, region, grade ...).
// They appear as columns above and can be used in access rules.
function SignInSettings({ roles, onSaved, onError }: { roles: string[]; onSaved: (m: string) => void; onError: (e: string) => void }) {
  const { data } = useLoad(() => api.get<SignUpSettings>("/api/auth/signup-settings"));
  const [su, setSu] = useState<SignUpSettings>({ open: false });
  const types = su.userTypes ?? [];
  const setType = (i: number, p: Partial<UserType>) => setSu({ ...su, userTypes: types.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  const approvals = [{ value: "", label: t("Active at once") }, { value: "auto", label: t("Active after e-mail confirmation") }, { value: "approval", label: t("E-mail confirmation, then approval") }];
  const [nu, setNu] = useState({ email: "", name: "", roles: [] as string[], password: "" });
  useEffect(() => { if (data) setSu(data); }, [data]);
  const addUser = async () => {
    try {
      const email = nu.email.trim().toLowerCase();
      await api.put(`/api/users/${encodeURIComponent(email)}`, { id: email, name: nu.name || email, email, roles: nu.roles, active: true });
      await api.put(`/api/users/${encodeURIComponent(email)}/password`, { password: nu.password, temporary: true });
      setNu({ email: "", name: "", roles: [], password: "" });
      onSaved(`${email}: ${t("account created; the password must be changed at the first sign-in")}`);
    } catch (x) { onError((x as Error).message); }
  };
  return (
    <div className="row2">
      <section className="card">
        <h3>{t("New account")}</h3>
        <Field label={t("E-mail")}><input type="email" value={nu.email} onChange={(x) => setNu({ ...nu, email: x.target.value })} /></Field>
        <Field label={t("Name")}><input value={nu.name} onChange={(x) => setNu({ ...nu, name: x.target.value })} /></Field>
        <Field label={t("Roles")}><Dropdown multiple allowCustom options={roles.map((r) => ({ value: r, label: r }))} value={nu.roles} onChange={(v) => setNu({ ...nu, roles: v })} /></Field>
        <Field label={t("Temporary password")}><input type="password" autoComplete="new-password" value={nu.password} onChange={(x) => setNu({ ...nu, password: x.target.value })} /></Field>
        <button className="btn" disabled={!nu.email || !nu.roles.length || nu.password.length < 8} onClick={addUser}>{t("Create account")}</button>
      </section>
      <section className="card">
        <h3>{t("Self sign-up")}</h3>
        <button type="button" className="fb-toggle" onClick={() => setSu({ ...su, open: !su.open })}><span>{t("Anyone can create an account on the sign-in page")}</span><i className={su.open ? "on" : ""} /></button>
        {su.open && <>
          <Field label={t("New accounts")}><Dropdown options={approvals} value={su.approval ?? ""} onChange={(v) => setSu({ ...su, approval: v })} /></Field>
          <button type="button" className="fb-toggle" onClick={() => setSu({ ...su, requireOrganization: !su.requireOrganization })}><span>{t("Organisation required")}</span><i className={su.requireOrganization ? "on" : ""} /></button>
          {!types.length && <Field label={t("Roles given to new accounts")}><Dropdown multiple allowCustom options={roles.map((r) => ({ value: r, label: r }))} value={su.roles ?? []} onChange={(v) => setSu({ ...su, roles: v })} /></Field>}
          <h3 className="mt">{t("User types")}</h3>
          {types.length > 0 && <table className="tbl">
            <thead><tr><th>{t("Label")}</th><th>{t("Key")}</th><th>{t("Roles")}</th><th /></tr></thead>
            <tbody>{types.map((x, i) => (
              <tr key={i}>
                <td><input value={x.label} onChange={(v) => setType(i, { label: v.target.value, key: x.key || v.target.value.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_|_$/g, "") })} /></td>
                <td><input className="mono" value={x.key} onChange={(v) => setType(i, { key: v.target.value.replace(/[^A-Za-z0-9_]/g, "") })} /></td>
                <td><Dropdown multiple allowCustom options={roles.map((r) => ({ value: r, label: r }))} value={x.roles ?? []} onChange={(v: any) => setType(i, { roles: v })} placeholder="—" /></td>
                <td><button className="fb-x" aria-label={t("Remove")} onClick={() => setSu({ ...su, userTypes: types.filter((_, j) => j !== i) })}>×</button></td>
              </tr>
            ))}</tbody>
          </table>}
          <button className="link" onClick={() => setSu({ ...su, userTypes: [...types, { key: "", label: "", roles: [] }] })}>+ {t("User type")}</button>
        </>}
        <button className="btn mt" onClick={() => api.put("/api/auth/signup-settings", su).then(() => onSaved(t("Saved"))).catch((x) => onError(x.message))}>{t("Save")}</button>
      </section>
    </div>
  );
}

function AttributesEditor({ attrs, onSaved, onError }: { attrs: UserAttribute[]; onSaved: () => void; onError: (e: string) => void }) {
  const [rows, setRows] = useState<UserAttribute[]>(attrs);
  useEffect(() => setRows(attrs), [attrs]);
  const set = (i: number, p: Partial<UserAttribute>) => setRows(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const save = () => api.put("/api/user-attributes", rows).then(onSaved).catch((x) => onError(x.message));
  return (
    <section className="card">
      <table className="tbl">
        <thead><tr><th>{t("Label")}</th><th>{t("Key")}</th><th>{t("Allowed values (empty = any)")}</th><th /></tr></thead>
        <tbody>{rows.map((r, i) => (
          <tr key={i}>
            <td><input value={r.label} onChange={(x) => set(i, { label: x.target.value, key: r.key || slugKey(x.target.value, "attribute", rows.filter((_, j) => j !== i).map((y) => y.key), "_") })} /></td>
            <td><input className="mono" value={r.key} onChange={(x) => set(i, { key: x.target.value.replace(/[^A-Za-z0-9_]/g, "") })} /></td>
            <td><Dropdown multiple allowCustom options={(r.options ?? []).map((o) => ({ value: o, label: o }))} value={r.options ?? []} onChange={(v: any) => set(i, { options: v })} placeholder={t("Any value")} /></td>
            <td><button className="fb-x" aria-label={t("Remove")} onClick={() => setRows(rows.filter((_, j) => j !== i))}>×</button></td>
          </tr>
        ))}</tbody>
      </table>
      <div className="bar mt"><button className="link" onClick={() => setRows([...rows, { key: "", label: "" }])}>+ {t("Attribute")}</button><span className="fb-sp" /><button className="btn" onClick={save}>{t("Save")}</button></div>
    </section>
  );
}
