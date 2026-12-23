"use client";
// Report templates: tabular reports over cases, run on screen, exported and scheduled.
import Link from "@/components/TLink";
import { useRouter } from "@/lib/nav";
import { api, ProcessDef } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { useMyAccess } from "@/lib/access";
import { timeOf, UNITS } from "@lowcode/dashboards/model";
import Nothing from "@/components/Nothing";
import { Err, Page, Field } from "@/components/ui";
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { type Subject } from "@lowcode/ui/RuleList";
import { starterReport } from "./doc";
import { GROUPS, newTemplate, ReportTemplate } from "./model";

/** What a report is grouped by; a field of the data by the length of time or just as one. */
function groupWords(by = "") {
  const time = timeOf(by), g = GROUPS.find((x) => x.value === (time?.date ?? by));
  const word = g ? t(g.label) : t("Case data");
  return time ? `${word}, ${t(UNITS.find((u) => u.value === time.unit)!.label)}` : word;
}

export default function ReportsPage() {
  const acc = useMyAccess();
  const r = useRouter();
  const canBuild = acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage";
  const { data, error } = useLoad(() => api.get<ReportTemplate[]>("/api/report-templates"));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [making, setMaking] = useState(false);
  const create = () => setMaking(true);
  return (
    <Page title={t("Reports")} actions={canBuild ? <button className="btn" onClick={create}>{t("New report")}</button> : null}>
      <Err e={error} />
      {making && <NewReport onClose={() => setMaking(false)} onMade={(id) => r.push(`/dashboards/reports/${id}?edit=1`)} />}
      {data?.length ? (
        <div className="tbl-wrap"><table className="tbl">
          <thead><tr><th>{t("Name")}</th><th>{t("Case type")}</th><th>{t("Grouped by")}</th><th>{t("Schedule")}</th><th>{t("Updated")}</th></tr></thead>
          <tbody>{data.map((x) => (
            <tr key={x.id}>
              <td><Link href={`/dashboards/reports/${x.id}`}>{x.name}</Link>{x.kind === "document" && (!x.live || x.draft) && <> <span className="tag kp-t">{t(x.live ? "Changed" : "Draft")}</span></>}{x.description && <div className="small muted">{x.description}</div>}</td>
              {x.kind === "document" ? <td colSpan={2}>{t("Written report")}</td> : <><td>{procs?.find((p) => p.key === x.process)?.name ?? (x.process || t("All case types"))}</td>
              <td>{groupWords(x.groupBy)}</td></>}
              <td className="small">{x.schedule?.enabled ? `${t(x.schedule.every)} ${x.schedule.at ?? ""}` : "—"}</td>
              <td className="small nw">{dt(x.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table></div>
      ) : data && <Nothing title={t("No report yet")} actions={canBuild && <button type="button" className="btn" onClick={create}>{t("New report")}</button>}>{t("A report puts figures and text on paper, to print, to edit further or to send out on a day you choose.")}</Nothing>}
    </Page>
  );
}

/** What kind of report, what it is called and which case types it is about: the first draft already has figures. */
function NewReport({ onClose, onMade }: { onClose: () => void; onMade: (id: string) => void }) {
  const { data: types } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields"));
  const [doc, setDoc] = useState(true);
  const [name, setName] = useState("");
  const [about, setAbout] = useState<string[]>([]);
  const [e, setE] = useState<string>();
  const create = () => (doc ? api.post<ReportTemplate>("/api/report-templates", { content: starterReport(name.trim(), (types ?? []).filter((x) => about.includes(x.key)), t) })
    : api.put<ReportTemplate>("/api/report-templates/new", { ...newTemplate(), name: name.trim(), process: about[0] })).then((x) => onMade(x.id!)).catch((x) => setE(x.message));
  return (
    <Modal title={t("New report")} onClose={onClose} footer={<>
      <button className="btn-o" style={{ border: 0, background: "var(--cds-button-secondary)", color: "var(--cds-text-on-color)" }} onClick={onClose}>{t("Cancel")}</button>
      <button className="btn" disabled={!name.trim()} onClick={() => void create()}>{t("Create")}</button>
    </>}>
      <Err e={e} />
      <div className="rp-kind">{[true, false].map((x) => <button key={String(x)} type="button" aria-pressed={doc === x} onClick={() => { setDoc(x); if (!x) setAbout(about.slice(0, 1)); }}>
        <b>{t(x ? "Written report" : "Table of cases")}</b><span className="small muted">{t(x ? "With a letterhead, text, figures, charts, tables and signatures, to print or edit in Word" : "One row per case, grouped and added up")}</span></button>)}</div>
      <Field label={t("Name")}><input autoFocus value={name} onChange={(x) => setName(x.target.value)} onKeyDown={(ev) => ev.key === "Enter" && name.trim() && void create()} /></Field>
      <Field label={t("About these case types")}><Dropdown multiple={doc} placeholder="All case types" options={(types ?? []).map((x) => ({ value: x.key, label: x.name }))} value={doc ? about : about[0]} onChange={(v) => setAbout(Array.isArray(v) ? v : v ? [v] : [])} /></Field>
    </Modal>
  );
}
