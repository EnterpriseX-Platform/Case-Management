"use client";
// Organisations people belong to, referred to by code. Import from CSV.
import DateInput from "@/components/DateInput";
import { t } from "@/lib/i18n";
import { useEffect, useState } from "react";
import { api, Organization } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { useDialog } from "@/components/useDialog";
import Dropdown from "@/components/Dropdown";
import DropZone from "@/components/DropZone";
import { Err, Field, Page, Status } from "@/components/ui";

type ImportResult = { created: number; updated: number; issues?: string[]; dryRun: boolean };
const day = (s?: string) => (s ? s.slice(0, 10) : "");
const toIso = (s: string) => (s ? new Date(s + "T00:00:00Z").toISOString() : undefined);

export default function Organizations() {
  const [q, setQ] = useState("");
  const { data, error, reload } = useLoad(() => api.get<Organization[]>(`/api/organizations?q=${encodeURIComponent(q)}`), [q]);
  const { data: cfg, reload: reloadCfg } = useLoad(() => api.get<{ types?: string[] }>("/api/organization-settings"));
  const [types, setTypes] = useState<string[]>([]);
  useEffect(() => setTypes(cfg?.types ?? []), [cfg]);
  const [edit, setEdit] = useState<Organization & { isNew?: boolean }>();
  const [csv, setCsv] = useState<string>();
  const [preview, setPreview] = useState<ImportResult>();
  const [tab, setTab] = useState<"list" | "import" | "types">("list");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  const ok = (m: string) => { setMsg(m); setE(undefined); };
  const save = () => edit && api.put(`/api/organizations/${encodeURIComponent(edit.code)}`, edit).then(() => { ok(t("Saved")); setEdit(undefined); reload(); }).catch((x) => setE(x.message));
  const run = (dryRun: boolean) => csv !== undefined && api.post<ImportResult>("/api/organizations/import", { csv, dryRun })
    .then((r) => { setPreview(r); if (!dryRun && !r.issues?.length) { ok(`${t("Imported")}: ${r.created} ${t("new")}, ${r.updated} ${t("updated")}`); setCsv(undefined); setPreview(undefined); reload(); } else setE(undefined); })
    .catch((x) => setE(x.message));
  return (
    <Page title={t("Organisations")} actions={tab === "list" && <button className="btn" onClick={() => setEdit({ code: "", name: "", active: true, isNew: true })}>{t("New organisation")}</button>}>
      {dlg.node}
      <div className="tabs">
        <button className={tab === "list" ? "on" : ""} onClick={() => setTab("list")}>{t("Organisations")} ({data?.length ?? 0})</button>
        <button className={tab === "import" ? "on" : ""} onClick={() => setTab("import")}>{t("Import CSV")}</button>
        <button className={tab === "types" ? "on" : ""} onClick={() => setTab("types")}>{t("Types")} ({types.length})</button>
      </div>
      <Err e={e ?? error} />{msg && <div className="ok">{msg}</div>}
      {tab === "list" && <>
        {edit && <section className="card">
          <div className="row3">
            <Field label={t("Code")}><input className="mono" value={edit.code} disabled={!edit.isNew} onChange={(x) => setEdit({ ...edit, code: x.target.value.trim() })} /></Field>
            <Field label={t("Name")}><input value={edit.name} onChange={(x) => setEdit({ ...edit, name: x.target.value })} /></Field>
            <Field label={t("Type")}><Dropdown options={types.map((x) => ({ value: x, label: x }))} value={edit.type ?? ""} onChange={(v) => setEdit({ ...edit, type: v })} placeholder="—" /></Field>
            <Field label={t("Effective from")}><DateInput value={day(edit.effectiveFrom)} onChange={(v) => setEdit({ ...edit, effectiveFrom: toIso(v) })} /></Field>
            <Field label={t("Effective to")}><DateInput value={day(edit.effectiveTo)} onChange={(v) => setEdit({ ...edit, effectiveTo: toIso(v) })} /></Field>
            <Field label={t("Active")}><button className={"check" + (edit.active ? " on" : "")} onClick={() => setEdit({ ...edit, active: !edit.active })}>{edit.active ? "✓" : ""}</button></Field>
          </div>
          <div className="bar"><button className="btn" disabled={!edit.code || !edit.name} onClick={save}>{t("Save")}</button><button className="link" onClick={() => setEdit(undefined)}>{t("Cancel")}</button></div>
        </section>}
        <div className="filters mt"><input placeholder={t("Code or name")} value={q} onChange={(x) => setQ(x.target.value)} /></div>
        <div className="tbl-fit"><table className="tbl">
          <thead><tr><th>{t("Code")}</th><th>{t("Name")}</th><th>{t("Type")}</th><th>{t("Effective")}</th><th>{t("Status")}</th><th /></tr></thead>
          <tbody>{(data ?? []).map((o) => (
            <tr key={o.code}>
              <td className="mono">{o.code}</td><td>{o.name}</td><td className="small">{o.type || "-"}</td>
              <td className="small nw">{day(o.effectiveFrom) || "…"} – {day(o.effectiveTo) || "…"}</td>
              <td><Status s={o.active ? "active" : "inactive"} /></td>
              <td className="nw"><button className="link" onClick={() => setEdit(o)}>{t("Edit")}</button>
                <button className="link danger" onClick={async () => (await dlg.confirm(`${t("Delete")} ${o.code}?`, { ok: t("Remove"), danger: true })) && api.del(`/api/organizations/${encodeURIComponent(o.code)}`).then(reload).catch((x) => setE(x.message))}>{t("Remove")}</button></td>
            </tr>
          ))}</tbody>
        </table></div>
      </>}
      {tab === "import" && <section className="card">
        <DropZone accept=".csv" label={t("CSV: code, name, type, active, effectiveFrom, effectiveTo")} onFiles={async (fs) => { setCsv(await fs[0].text()); setPreview(undefined); }} />
        {csv !== undefined && <div className="bar"><button className="btn-o" onClick={() => run(true)}>{t("Check")}</button><button className="btn" disabled={!preview || !!preview.issues?.length} onClick={() => run(false)}>{t("Import")}</button></div>}
        {preview && <div className="mt">
          <div className="small">{preview.created} {t("new")} · {preview.updated} {t("updated")}</div>
          {!!preview.issues?.length && <div className="err">{preview.issues.map((x) => <div key={x}>{x}</div>)}</div>}
        </div>}
      </section>}
      {tab === "types" && <section className="card narrow">
        <Field label={t("Organisation types")}><Dropdown multiple allowCustom options={types.map((x) => ({ value: x, label: x }))} value={types} onChange={(v: any) => setTypes(v)} placeholder={t("Type a name")} /></Field>
        <button className="btn" onClick={() => api.put("/api/organization-settings", { types }).then(() => { ok(t("Saved")); reloadCfg(); }).catch((x) => setE(x.message))}>{t("Save")}</button>
      </section>}
    </Page>
  );
}
