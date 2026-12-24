"use client";
// Import: rows of a spreadsheet (components/ImportCenter), or a flow, form or
// whole pack made elsewhere. Always previews before committing.
import { t } from "@/lib/i18n";
import { useState } from "react";
import { api, ProcessDef } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import DropZone from "@lowcode/ui/DropZone";
import ImportCenter from "@/components/ImportCenter";
import { Err, Field, Page } from "@/components/ui";

const KINDS = [
  { value: "", label: "Detect from file" }, { value: "bpmn", label: "Flow from another program (BPMN 2.0)" },
  { value: "pack", label: "Pack from this system (.cmpack)" }, { value: "form", label: "Form (JSON)" },
];
type Preview = { preview: boolean; summary: Record<string, any>; warnings?: string[]; bundle?: any };

export default function Import() {
  const [tab, setTab] = useState<"rows" | "packs">("rows");
  return <Page title={t("Import")}>
    <div className="tabs"><button className={tab === "rows" ? "on" : ""} onClick={() => setTab("rows")}>{t("Rows of a spreadsheet")}</button>
      <button className={tab === "packs" ? "on" : ""} onClick={() => setTab("packs")}>{t("Flows, forms and packs")}</button></div>
    {tab === "rows" ? <ImportCenter /> : <Packs />}
  </Page>;
}

function Packs() {
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: jobs, reload } = useLoad(() => api.get<any[]>("/api/imports"));
  const [file, setFile] = useState<File>();
  const [kind, setKind] = useState("");
  const [key, setKey] = useState("");
  const [p, setP] = useState<Preview>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const send = async (commit: boolean) => {
    if (!file) return;
    const fd = new FormData();
    fd.append("file", file);
    fd.append("kind", kind);
    fd.append("processKey", key);
    if (commit) fd.append("commit", "1");
    setE(undefined); setMsg(undefined);
    try {
      const r = await api.upload<any>("/api/imports", fd);
      if (commit) { setMsg(t("Import completed")); setP(undefined); reload(); } else setP(r);
    } catch (x: any) { setE(x.message); }
  };
  return (
    <>
      <div className="card">
        <div className="row2">
          <Field label={t("Source type")}><Dropdown options={KINDS.map((k) => ({ ...k, label: t(k.label) }))} value={kind} onChange={setKind} /></Field>
          <Field label={t("Into this case type (empty = as the file says)")}>
            <Dropdown allowCustom options={(procs ?? []).map((x) => ({ value: x.key, label: x.name }))} value={key} onChange={setKey} />
          </Field>
        </div>
        <DropZone accept=".bpmn,.xml,.zip,.cmpack,.json" onFiles={(f) => { setFile(f[0]); setP(undefined); }} />
        <div className="bar"><button className="btn-o" disabled={!file} onClick={() => send(false)}>{t("Preview import")}</button></div>
        <Err e={e} />{msg && <div className="ok">{msg}</div>}
        {p && (
          <div className="mt">
            <h3>{t("Preview result")}</h3>
            <table className="tbl"><tbody>
              <tr><td>{t("Case types")}</td><td>{(p.summary.processes ?? []).join(", ") || "-"}</td></tr>
              <tr><td>{t("Forms")}</td><td>{p.summary.forms}</td></tr>
              <tr><td>{t("Screens")}</td><td>{p.summary.screens}</td></tr>
              {!!p.summary.calendars && <tr><td>{t("Calendars")}</td><td>{p.summary.calendars}</td></tr>}
            </tbody></table>
            {(p.warnings ?? []).map((w) => <div key={w} className="warn">{w}</div>)}
            <div className="bar"><button className="btn" onClick={() => send(true)}>{t("Import")}</button></div>
          </div>
        )}
      </div>
      <section className="card mt">
        <h3>{t("Import history")}</h3>
        <table className="tbl">
          <thead><tr><th>{t("Time")}</th><th>{t("File")}</th><th>{t("Result")}</th><th>{t("Summary")}</th><th>{t("Imported by")}</th></tr></thead>
          <tbody>{(jobs ?? []).map((j) => (
            <tr key={j.id}><td className="nw">{dt(j.createdAt)}</td><td>{j.fileName}</td><td>{j.status === "committed" ? t("Succeeded") : t("Failed")}</td>
              <td className="small">{j.issues?.join("; ") || `${t("Case types")} ${j.summary?.processes?.length ?? 0}, ${t("Forms")} ${j.summary?.forms ?? 0}, ${t("Cases")} ${j.summary?.casesCreated ?? 0}`}</td><td>{j.createdBy}</td></tr>
          ))}</tbody>
        </table>
      </section>
    </>
  );
}
