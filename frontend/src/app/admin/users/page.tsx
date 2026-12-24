"use client";
// Users (components/people), how they come in, and work queues with members
// and supervisors.
import { slugKey } from "@lowcode/core/keys";
import { useEffect, useState } from "react";
import { api, Organization, Queue, SignUpSettings, UserAttribute, UserProfile, UserType } from "@/lib/api";
import { learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import { useDialog } from "@lowcode/ui/useDialog";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import FactsEditor, { withKeys } from "@/components/FactsEditor";
import ImportTable from "@/components/ImportTable";
import PeopleList from "@/components/people/PeopleList";
import { Err, Field } from "@/components/ui";
import { Page } from "@/components/ui";
import { authConfig } from "@/lib/localAuth";
import { roleOptions } from "@/lib/rolenames";
import { roleText } from "@/lib/app";
import { personLabel } from "@lowcode/core/people";
import Technical, { wrongKey } from "../../Technical";

export default function UsersQueues() {
  const { data: users, reload: reloadU } = useLoad(() => api.get<UserProfile[]>("/api/users"));
  const { data: queues, reload: reloadQ } = useLoad(() => api.get<Queue[]>("/api/queues"));
  const [tab, setTab] = useState<"users" | "import" | "queues" | "attributes" | "signin">("users");
  const [auth, setAuth] = useState({ local: false, mail: false });
  useEffect(() => { authConfig().then((c) => setAuth({ local: c.mode === "local", mail: c.mode === "local" && !!c.reset })); }, []);
  const { local } = auth;
  const dlg = useDialog();
  const [q, setQ] = useState<Queue | null>(null), [typed, setTyped] = useState<string>(); // a queue without a key is a new one
  const taken = (queues ?? []).map((x) => x.key), qKey = q?.key || (typed ?? (q?.name.trim() ? slugKey(q.name, "queue", taken) : ""));
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const uo = (users ?? []).map((u) => ({ value: u.id, label: personLabel(u), hint: u.id }));
  const { data: known, reload: reloadR } = useLoad(() => api.get<string[]>("/api/known-roles").catch(() => [] as string[]));
  const roles = roleOptions(known ?? []);
  const { data: attrs, reload: reloadA } = useLoad(() => api.get<UserAttribute[]>("/api/user-attributes").catch(() => [] as UserAttribute[]));
  const { data: orgs } = useLoad(() => api.get<Organization[]>("/api/organizations").catch(() => [] as Organization[]));
  const { data: signUp, reload: reloadS } = useLoad(() => api.get<SignUpSettings>("/api/auth/signup-settings").catch(() => ({ open: false }) as SignUpSettings));
  const reloadAll = () => { reloadU(); reloadR(); reloadS(); };
  const ok = (m: string) => { setMsg(m); setE(undefined); };
  const saveQueue = () => q && api.put<Queue>(`/api/queues/${qKey}`, { ...q, key: qKey }).then((x) => { learn("queue", qKey, x.id ?? ""); ok(t("Saved")); setQ(null); reloadQ(); }).catch((x) => setE(x.message));
  return (
    <Page title={t("Users & queues")}>
      {dlg.node}
      <div className="tabs">
        <button className={tab === "users" ? "on" : ""} onClick={() => setTab("users")}>{t("Users")} ({users?.length ?? 0})</button>
        <button className={tab === "import" ? "on" : ""} onClick={() => setTab("import")}>{t("Import")}</button>
        <button className={tab === "queues" ? "on" : ""} onClick={() => setTab("queues")}>{t("Queues")} ({queues?.length ?? 0})</button>
        <button className={tab === "attributes" ? "on" : ""} onClick={() => setTab("attributes")}>{t("Attributes")} ({attrs?.length ?? 0})</button>
        {local && <button className={tab === "signin" ? "on" : ""} onClick={() => setTab("signin")}>{t("Sign-in")}</button>}
      </div>
      <Err e={e} />{msg && <div className="ok">{msg}</div>}
      {tab === "users" && <PeopleList orgs={orgs ?? []} choices={{ roles: known ?? [], attrs: attrs ?? [], types: signUp?.userTypes ?? [], ...auth }} onChanged={reloadAll} />}
      {tab === "import" && <ImportTable target="users" onDone={reloadAll} />}
      {tab === "signin" && <SignInSettings roles={known ?? []} mail={auth.mail} onSaved={(m) => { ok(m); reloadAll(); }} onError={setE} />}
      {tab === "attributes" && <AttributesEditor attrs={attrs ?? []} onSaved={() => { ok(t("Saved")); reloadA(); }} onError={setE} />}
      {tab === "queues" && (
        <>
          <div className="bar" style={{ marginTop: 0, marginBottom: 16 }}><button className="btn" onClick={() => { setTyped(undefined); setQ({ key: "", name: "", members: [], roles: [], supervisors: [] }); }}>{t("New queue")}</button></div>
          {q && (
            <section className="card">
              <div className="row3">
                <Field label={t("Name")}><input value={q.name} onChange={(x) => setQ({ ...q, name: x.target.value })} /></Field>
                <Field label={t("Members by role")}><Dropdown multiple allowCustom options={roles} value={q.roles ?? []} onChange={(v) => setQ({ ...q, roles: v })} placeholder="—" /></Field>
                <Field label={t("Members")}><Dropdown multiple options={uo} value={q.members ?? []} onChange={(v) => setQ({ ...q, members: v })} placeholder="—" /></Field>
                <Field label={t("Supervisors")}><Dropdown multiple options={uo} value={q.supervisors ?? []} onChange={(v) => setQ({ ...q, supervisors: v })} placeholder="—" /></Field>
              </div>
              {!q.key && <Technical value={qKey} taken={taken} onChange={(k) => setTyped(k.toLowerCase())} />}
              <div className="bar"><button className="btn" disabled={!qKey || (!q.key && !!wrongKey(qKey, taken)) || !q.name} onClick={saveQueue}>{t("Save")}</button><button className="link" onClick={() => setQ(null)}>{t("Cancel")}</button></div>
            </section>
          )}
          <table className="tbl mt">
            <thead><tr><th>{t("Queue")}</th><th>{t("Members by role")}</th><th>{t("Members")}</th><th>{t("Supervisors")}</th><th /></tr></thead>
            <tbody>{(queues ?? []).map((x) => (
              <tr key={x.key}>
                <td>{x.name}<div className="small muted mono dev-only">{x.key}</div></td>
                <td className="small">{(x.roles ?? []).map(roleText).join(", ") || "-"}</td>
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
// They are filled in per person and can be used in access rules.
function SignInSettings({ roles, mail, onSaved, onError }: { roles: string[]; mail: boolean; onSaved: (m: string) => void; onError: (e: string) => void }) {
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
      const u = await api.post<UserProfile>("/api/users", { email, name: nu.name || email, roles: nu.roles, active: true }), at = encodeURIComponent(u.uid ?? u.id);
      if (nu.password) await api.put(`/api/users/${at}/password`, { password: nu.password, temporary: true });
      else await api.post(`/api/people/${at}/invite`);
      setNu({ email: "", name: "", roles: [], password: "" });
      onSaved(`${email}: ${nu.password ? t("account created; the password must be changed at the first sign-in") : t("The link was sent")}`);
    } catch (x) { onError((x as Error).message); }
  };
  return (
    <div className="row2">
      <section className="card">
        <h3>{t("New account")}</h3>
        <Field label={t("E-mail")}><input type="email" value={nu.email} onChange={(x) => setNu({ ...nu, email: x.target.value })} /></Field>
        <Field label={t("Name")}><input value={nu.name} onChange={(x) => setNu({ ...nu, name: x.target.value })} /></Field>
        <Field label={t("Roles")}><Dropdown multiple allowCustom options={roleOptions(roles)} value={nu.roles} onChange={(v) => setNu({ ...nu, roles: v })} /></Field>
        <Field label={t("Temporary password")} hint={mail ? t("Empty = send a link to choose a password") : undefined}><input type="password" autoComplete="new-password" value={nu.password} onChange={(x) => setNu({ ...nu, password: x.target.value })} /></Field>
        <button className="btn" disabled={!nu.email || !nu.roles.length || (nu.password || !mail ? nu.password.length < 8 : false)} onClick={addUser}>{t("Create account")}</button>
      </section>
      <section className="card">
        <h3>{t("Self sign-up")}</h3>
        <button type="button" className="fb-toggle" onClick={() => setSu({ ...su, open: !su.open })}><span>{t("Anyone can create an account on the sign-in page")}</span><i className={su.open ? "on" : ""} /></button>
        {su.open && <>
          <Field label={t("New accounts")}><Dropdown options={approvals} value={su.approval ?? ""} onChange={(v) => setSu({ ...su, approval: v })} /></Field>
          <button type="button" className="fb-toggle" onClick={() => setSu({ ...su, requireOrganization: !su.requireOrganization })}><span>{t("Organisation required")}</span><i className={su.requireOrganization ? "on" : ""} /></button>
          {!types.length && <Field label={t("Roles given to new accounts")}><Dropdown multiple allowCustom options={roleOptions(roles)} value={su.roles ?? []} onChange={(v) => setSu({ ...su, roles: v })} /></Field>}
          <h3 className="mt">{t("User types")}</h3>
          {types.length > 0 && <table className="tbl">
            <thead><tr><th>{t("Label")}</th><th>{t("Key")}</th><th>{t("Roles")}</th><th /></tr></thead>
            <tbody>{types.map((x, i) => (
              <tr key={i}>
                <td><input value={x.label} onChange={(v) => setType(i, { label: v.target.value, key: x.key || v.target.value.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_|_$/g, "") })} /></td>
                <td><input className="mono" value={x.key} onChange={(v) => setType(i, { key: v.target.value.replace(/[^A-Za-z0-9_]/g, "") })} /></td>
                <td><Dropdown multiple allowCustom options={roleOptions(roles)} value={x.roles ?? []} onChange={(v: any) => setType(i, { roles: v })} placeholder="—" /></td>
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
  return (
    <section className="card">
      <FactsEditor rows={rows} set={setRows} none={t("No facts about people yet, for example department or grade.")} />
      <div className="bar mt"><button className="btn" onClick={() => api.put("/api/user-attributes", withKeys(rows)).then(onSaved).catch((x) => onError(x.message))}>{t("Save")}</button></div>
    </section>
  );
}
