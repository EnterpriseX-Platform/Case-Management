"use client";
// Other systems that work in the app: each has its own secret and the roles
// of the app it was given. The secret is shown once.
import { useState } from "react";
import { api } from "@/lib/api";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err } from "@/components/ui";
import { SystemSettings } from "./SystemSettings";

export type System = { id: string; name: string; roles: string[]; expires: string; lastUsed?: string; revoked?: string; secret?: string; paused?: string; oldUntil?: string; addresses?: string[]; lastFrom?: string; refusedFrom?: string };
const DAYS = [30, 90, 180, 365];

export function Systems({ app, roles }: { app: string; roles: { value: string; label: string }[] }) {
  const { data, error, reload } = useLoad(() => api.get<System[]>(`/api/apps/${app}/systems`), [app]);
  const [add, setAdd] = useState<{ name: string; roles: string[]; days: number }>();
  const [made, setMade] = useState<System>();
  const [end, setEnd] = useState<System>();
  const [copied, setCopied] = useState(false);
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState("");
  const run = (p: Promise<void>) => { setBusy(true); setE(""); p.then(reload).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const label = (k: string) => roles.find((r) => r.value === k)?.label ?? k;
  const [edit, setEdit] = useState<System>();
  const state = (s: System) => s.revoked ? t("Ended") : s.paused ? t("Paused") : new Date(s.expires) <= new Date() ? t("Out of date") : `${t("Works until")} ${date(s.expires)}`;
  return (
    <section className="card">
      <h3>{t("Other systems")}</h3>
      <p className="small muted">{t("Another system opens and works on cases of this app over the API, as a role of the app allows. It reaches nothing else.")}</p>
      <Err e={error} />
      {!!data?.length && <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("System")}</th><th>{t("Roles")}</th><th>{t("Secret")}</th><th>{t("Last used")}</th><th /></tr></thead><tbody>{data.map((s) => (
        <tr key={s.id} className={s.revoked ? "muted" : ""}><td>{s.name}{!!s.addresses?.length && !s.revoked && <div className="small muted">{t("only from")} {s.addresses.slice(0, 2).join(", ")}{s.addresses.length > 2 && ` +${s.addresses.length - 2}`}</div>}</td><td>{s.roles.map(label).join(", ")}</td><td>{state(s)}{s.oldUntil && !s.revoked && new Date(s.oldUntil) > new Date() && <div className="small muted">{t("the old one until")} {date(s.oldUntil)}</div>}</td><td>{s.lastUsed ? date(s.lastUsed) : "–"}</td>
          <td className="r">{!s.revoked && <button className="link" onClick={() => { setE(""); setEdit(s); }}>{t("Settings")}</button>}{!s.revoked && <button className="link danger" onClick={() => { setE(""); setEnd(s); }}>{t("End access")}</button>}</td></tr>))}</tbody></table></div>}
      <button className="btn-o" onClick={() => { setE(""); setAdd({ name: "", roles: [], days: 90 }); }}>{t("Add a system")}</button>
      {add && <Modal title={t("Add a system")} onClose={() => setAdd(undefined)} footer={<><button className="btn-s" onClick={() => setAdd(undefined)}>{t("Cancel")}</button>
        <button className="btn" disabled={busy || !add.name.trim() || !add.roles.length} onClick={() => run(api.post<System>(`/api/apps/${app}/systems`, add).then((x) => { setAdd(undefined); setCopied(false); setMade(x); }))}>{t("Make the secret")}</button></>}>
        <Err e={e} />
        <label className="fld"><span className="fld-l">{t("Name of the system")}</span><input autoFocus value={add.name} maxLength={120} onChange={(x) => setAdd({ ...add, name: x.target.value })} /></label>
        <div className="fld"><span className="fld-l">{t("What it may do: as these roles")}</span><Dropdown multiple placeholder="Choose roles" value={add.roles} options={roles} onChange={(v) => setAdd({ ...add, roles: v })} /></div>
        <div className="fld"><span className="fld-l">{t("The secret works for")}</span><Dropdown value={String(add.days)} options={DAYS.map((d) => ({ value: String(d), label: `${d} ${t("days")}` }))} onChange={(v) => v && setAdd({ ...add, days: Number(v) })} /></div>
      </Modal>}
      {edit && <SystemSettings app={app} s={edit} onClose={() => setEdit(undefined)} onChanged={reload} onSecret={(x) => { setEdit(undefined); setCopied(false); setMade(x); reload(); }} />}
      {made && <Modal title={made.name} onClose={() => setMade(undefined)} footer={<button className="btn" onClick={() => setMade(undefined)}>{t("I have kept it")}</button>}>
        <p>{t("Keep this secret now. It is not shown again; if it is lost, make a new one.")}</p>
        <pre className="mono" style={{ whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{made.secret}</pre>
        <button className="btn-o" onClick={() => navigator.clipboard?.writeText(made.secret ?? "").then(() => setCopied(true)).catch(() => {})}>{copied ? t("Copied") : t("Copy")}</button>
        <p className="small muted">{t("The system sends it with every call:")} <code>Authorization: Bearer …</code></p>
      </Modal>}
      {end && <Modal title={`${t("End access")}: ${end.name}`} onClose={() => setEnd(undefined)} footer={<><button className="btn-s" onClick={() => setEnd(undefined)}>{t("Cancel")}</button>
        <button className="btn danger" disabled={busy} onClick={() => run(api.del(`/api/apps/${app}/systems/${end.id}`).then(() => setEnd(undefined)))}>{t("End access")}</button></>}>
        <Err e={e} /><p>{t("Its secret stops working at once and cannot be brought back.")}</p>
      </Modal>}
    </section>
  );
}
