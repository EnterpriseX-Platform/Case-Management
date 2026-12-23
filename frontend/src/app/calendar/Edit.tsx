"use client";
// The windows of a calendar: one activity, the calendar itself, and a table read from Excel.
import { useState } from "react";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import DropZone from "@lowcode/ui/DropZone";
import { FileField } from "@lowcode/forms/Files";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "@/components/ui";
import { useDialog } from "@lowcode/ui/useDialog";
import { Activity, Imported, Plan, STATES } from "@/lib/activities";
import { api, ProcessDef } from "@/lib/api";
import { t } from "@/lib/i18n";
import { orgOptions } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";
import { roleOptions } from "@/lib/rolenames";

const Foot = ({ onClose, onOk, ok, off, more }: { onClose: () => void; onOk: () => void; ok: string; off?: boolean; more?: React.ReactNode }) => <>{more}
  <button className="btn-o" style={{ border: 0, background: "var(--cds-button-secondary)", color: "var(--cds-text-on-color)" }} onClick={onClose}>{t("Cancel")}</button>
  <button className="btn" disabled={off} onClick={onOk}>{t(ok)}</button></>;

export function EditActivity({ plan, first, onClose, onDone }: { plan: Plan; first: Partial<Activity>; onClose: () => void; onDone: () => void }) {
  const [a, setA] = useState(first);
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const { data: orgs } = useLoad(() => orgOptions().catch(() => []));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]));
  const dlg = useDialog(), url = `/api/calendars/${plan.id}/activities`;
  const set = (p: Partial<Activity>) => setA({ ...a, ...p });
  const off = !plan.mayEdit;
  const save = () => { setBusy(true); (a.id ? api.put(`${url}/${a.id}`, a) : api.post(url, a)).then(onDone).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const remove = async () => { if (await dlg.confirm(`${t("Delete")} “${a.title}”?`, { ok: t("Delete"), danger: true })) api.del(`${url}/${a.id}`).then(onDone).catch((x) => setE(x.message)); };
  return <Modal sheet title={t(a.id ? "Activity" : "New activity")} onClose={onClose} footer={off ? <button className="btn" onClick={onClose}>{t("Close")}</button>
    : <Foot onClose={onClose} onOk={save} ok="Save" off={busy || !a.title?.trim() || !a.from} more={a.id && <button className="btn-s danger" onClick={() => void remove()}>{t("Delete")}</button>} />}>
    <Err e={e} />{dlg.node}
    <Field label={t("Name")}><input autoFocus={!a.id} disabled={off} value={a.title ?? ""} onChange={(x) => set({ title: x.target.value })} /></Field>
    <div className="row2"><Field label={t("Begins")}><DateInput disabled={off} label={t("Begins")} value={a.from} onChange={(from) => set({ from, to: !a.to || a.to < from || a.to === a.from ? from : a.to })} /></Field>
      <Field label={t("Ends")}><DateInput disabled={off} label={t("Ends")} value={a.to} onChange={(to) => set({ to })} /></Field></div>
    <div className="row2"><Field label={t("Group")}><Dropdown disabled={off} placeholder="None" options={plan.groups.map((g) => ({ value: g.key, label: g.name }))} value={a.group ?? ""} onChange={(v) => set({ group: v || undefined })} /></Field>
      <Field label={t("Status")}><Dropdown disabled={off} options={STATES.map((s) => ({ value: s.value || "plan", label: t(s.label) }))} value={a.status || "plan"} onChange={(v) => set({ status: (v === "plan" ? "" : v || "") as Activity["status"] })} /></Field></div>
    <Field label={t("Responsible organisation")}><Dropdown disabled={off} placeholder="None" options={orgs ?? []} value={a.org ?? ""} onChange={(v) => set({ org: v || undefined })} /></Field>
    <Field label={t("Case type people open for it")}><Dropdown disabled={off} placeholder="None" options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} value={a.process ?? ""} onChange={(v) => set({ process: v || undefined })} /></Field>
    <Field label={t("Details")}><textarea rows={3} disabled={off} value={a.note ?? ""} onChange={(x) => set({ note: x.target.value })} /></Field>
    <div className="field"><label>{t("Files")}</label><FileField readOnly={off} value={a.files ?? []} onChange={(files) => set({ files })} /></div>
  </Modal>;
}

export function EditPlan({ first, onClose, onDone }: { first: Partial<Plan>; onClose: () => void; onDone: (id?: string) => void }) {
  const [p, setP] = useState<Partial<Plan>>({ groups: [], ...first });
  const [e, setE] = useState<string>();
  const { data: roles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const dlg = useDialog(), groups = p.groups ?? [], set = (x: Partial<Plan>) => setP({ ...p, ...x });
  const save = () => { const b = { ...p, groups: groups.filter((g) => g.name.trim()) }; (p.id ? api.put<Plan>(`/api/calendars/${p.id}`, b) : api.post<Plan>("/api/calendars", b)).then((x) => onDone(x.id)).catch((x) => setE(x.message)); };
  const remove = async () => { if (await dlg.confirm(`${t("Delete the calendar")} “${first.name}”?`, { ok: t("Delete"), danger: true, body: t("All its activities are deleted as well.") })) api.del(`/api/calendars/${p.id}`).then(() => onDone()).catch((x) => setE(x.message)); };
  const opts = roleOptions(roles ?? []);
  return <Modal sheet title={t(p.id ? "Settings of the calendar" : "New calendar")} onClose={onClose} footer={<Foot onClose={onClose} onOk={save} ok="Save" off={!p.name?.trim()} more={p.id && <button className="btn-s danger" onClick={() => void remove()}>{t("Delete the calendar")}</button>} />}>
    <Err e={e} />{dlg.node}
    <Field label={t("Name")}><input autoFocus value={p.name ?? ""} onChange={(x) => set({ name: x.target.value })} /></Field>
    <Field label={t("In one line, what it is for")}><input value={p.about ?? ""} onChange={(x) => set({ about: x.target.value })} /></Field>
    <div className="field"><label>{t("Groups of activities")}</label><div className="rb-vals">{groups.map((g, i) => <div key={g.key} className="ac-ge"><input aria-label={t("Name of the group")} value={g.name} onChange={(x) => set({ groups: groups.map((y) => (y === g ? { ...g, name: x.target.value } : y)) })} />
      <button type="button" className="link small" disabled={!i} onClick={() => { const n = groups.slice(); [n[i - 1], n[i]] = [n[i], n[i - 1]]; set({ groups: n }); }}>{t("Up")}</button>
      <button type="button" className="link small danger" onClick={() => set({ groups: groups.filter((y) => y !== g) })}>{t("Remove")}</button></div>)}
      <button type="button" className="link small" onClick={() => set({ groups: [...groups, { key: Math.random().toString(36).slice(2, 9), name: "" }] })}>+ {t("Add a group")}</button></div></div>
    <Field label={t("Who sees it")}><Dropdown multiple placeholder="Everyone" options={opts} value={p.read ?? []} onChange={(read: string[]) => set({ read })} /></Field>
    <Field label={t("Who changes the activities")}><Dropdown multiple placeholder="Only you and administrators" options={[{ value: "*", label: t("Everyone") }, ...opts]} value={p.edit ?? []} onChange={(edit: string[]) => set({ edit })} /></Field>
  </Modal>;
}

export function ReadExcel({ plan, year, onClose, onDone }: { plan: Plan; year: number; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState<File>();
  const [r, setR] = useState<Imported>();
  const [e, setE] = useState<string>();
  const send = (file: File, go: boolean) => api.upload<Imported>(`/api/calendars/${plan.id}/import?name=${encodeURIComponent(file.name)}${go ? "" : "&try=1"}`, file);
  const pick = (file?: File) => { if (!file) return; setF(file); setR(undefined); setE(undefined); send(file, false).then(setR).catch((x) => setE(x.message)); };
  return <Modal title={t("Read from Excel")} onClose={onClose} footer={<Foot onClose={onClose} ok="Put into the calendar" off={!f || !r || r.problems.length > 0 || r.add + r.change === 0} onOk={() => send(f!, true).then(onDone).catch((x) => setE(x.message))} />}>
    <ol className="ac-steps"><li>{t("Download the table, also when the calendar is still empty.")} <button type="button" className="link" onClick={() => api.download(`/api/calendars/${plan.id}/xlsx?year=${year}`).catch((x) => setE(x.message))}>{t("Download Excel")}</button></li>
      <li>{t("Change rows or add new ones below. Leave the code of a new row empty.")}</li><li>{t("Choose the file here. You see what changes before it is stored.")}</li></ol>
    <DropZone accept=".xlsx,.csv" onFiles={(fs) => pick(fs[0])} />
    <Err e={e} />
    {r && <div role="status"><p><b>{f?.name}</b>: {r.add} {t("new")}, {r.change} {t("changed")}, {r.same} {t("the same")}</p>
      {r.problems.length > 0 && <><p className="late-t">{t("Nothing is stored until these rows are right:")}</p><ul>{r.problems.slice(0, 20).map((p) => <li key={p.row}>{t("Row")} {p.row}: {p.what}</li>)}</ul></>}</div>}
  </Modal>;
}
