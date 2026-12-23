"use client";
// Data from a spreadsheet: what it becomes, a set-up kept from last time, and
// the table that maps and checks it. Below it the history of runs.
import { useState } from "react";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { currentLang, t } from "@/lib/i18n";
import { IntakeChoice, IntakeJob, IntakeRun } from "@/lib/intake";
import { say } from "@/lib/say";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import ImportTable, { countWords } from "@/components/ImportTable";
import { useDialog } from "@lowcode/ui/useDialog";
import { Empty, Err, Field } from "@/components/ui";

const KIND: Record<string, string> = { cases: "Cases" };
/** Names of the platform are translated, those of the builder stand as they are. */
const nameOf = (c: IntakeChoice) => (c.kind === "cases" ? c.name : t(c.name));

export default function ImportCenter() {
  const { data: choices, error } = useLoad(() => api.get<IntakeChoice[]>("/api/import-targets"));
  const { data: jobs, reload: reloadJobs } = useLoad(() => api.get<IntakeJob[]>("/api/import-jobs"));
  const { data: runs, reload: reloadRuns } = useLoad(() => api.get<IntakeRun[]>("/api/import-runs"));
  const [target, setTarget] = useState("");
  const [start, setStart] = useState<IntakeJob>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  const label = (key: string) => { const c = choices?.find((x) => x.key === key); return c ? nameOf(c) + (c.app ? ` (${c.app})` : "") : key; };
  const keep = async (j: IntakeJob) => {
    const s = await api.put<IntakeJob>("/api/import-jobs", j);
    setMsg(`${s.name}: ${t("Saved")}`); reloadJobs();
  };
  const drop = async (j: IntakeJob) => {
    if (!await dlg.confirm(`${t("Delete the set-up")} ${j.name}?`, { ok: t("Delete"), danger: true })) return;
    api.del(`/api/import-jobs/${j.id}`).then(() => { if (start?.id === j.id) setStart(undefined); reloadJobs(); }).catch((x) => setE(say(x.message)));
  };
  const mine = (jobs ?? []).filter((j) => !target || j.target === target);
  return <>
    {dlg.node}<Err e={e ?? error} />{msg && <div className="ok" role="status">{msg}</div>}
    <div className="row2">
      <Field label={t("What the rows become")}><Dropdown value={target} placeholder={t("Choose")} onChange={(v) => { setTarget(v ?? ""); setStart(undefined); setMsg(undefined); }}
        options={(choices ?? []).map((c) => ({ value: c.key, label: nameOf(c), hint: [KIND[c.kind] && t(KIND[c.kind]), c.app].filter(Boolean).join(", ") || undefined }))} /></Field>
      {!!jobs?.length && <Field label={t("Set-up kept from last time")}><Dropdown value={start?.id ?? ""} placeholder={t("None")} onChange={(v) => { const j = jobs.find((x) => x.id === v); setStart(j); if (j) setTarget(j.target); }}
        options={[{ value: "", label: t("None") }, ...mine.map((j) => ({ value: j.id!, label: j.name!, hint: label(j.target) }))]} /></Field>}
    </div>
    {start && <p className="small muted">{t("Saved")}: {start.savedBy} {dt(start.savedAt)} <button className="link danger" onClick={() => drop(start)}>{t("Delete the set-up")}</button></p>}
    {target ? <ImportTable target={target} start={start} keep={keep} onDone={reloadRuns} /> : <Empty>{t("Choose what the rows become. Every row is checked before anything is saved.")}</Empty>}
    <section className="card mt"><h3>{t("Import history")}</h3>
      {!runs?.length ? <p className="muted small">{t("Nothing was imported yet.")}</p> : <div className="tbl-fit"><table className="tbl">
        <thead><tr><th>{t("Time")}</th><th>{t("Into")}</th><th>{t("File")}</th><th>{t("Result")}</th><th>{t("Imported by")}</th><th /></tr></thead>
        <tbody>{runs.map((r) => <tr key={r.id}><td className="nw">{dt(r.at)}</td><td>{label(r.target) === r.target ? r.name : label(r.target)}{r.job && <div className="small muted">{r.job}</div>}</td><td className="in-ex">{r.file || t("Pasted cells")}</td>
          <td className="small">{countWords(r.counts)}</td><td className="small">{r.by}</td>
          <td>{r.refused && <button className="link" onClick={() => api.download(`/api/import-runs/${r.id}/refused?lang=${currentLang()}`).catch((x) => setE(say(x.message)))}>{t("Refused rows as a file")}</button>}</td></tr>)}</tbody>
      </table></div>}
      <p className="small muted">{t("Refused rows are kept for 30 days.")}</p>
    </section>
  </>;
}
