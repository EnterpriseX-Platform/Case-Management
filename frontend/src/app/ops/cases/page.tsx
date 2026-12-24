"use client";
// Case explorer: find cases by type, step, stage, person or SLA and open the
// inspector. Filters come from the URL so other views can link here.
import Link from "@/components/TLink";
import { useEffect, useState } from "react";
import { api, Case, ProcessDef } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { nameWords } from "@/lib/words";
import ExportCases from "@/components/ExportCases";
import Nothing from "@/components/Nothing";
import { Err, Page, Status } from "@/components/ui";
import { nameIn } from "../../named";

type Row = Case & { steps?: string[] | null; stageName?: string; assignee: string; who?: string; dueAt?: string; overdue: boolean; incident: boolean };
const KEYS = ["process", "version", "node", "stage", "status", "assignee", "sla", "q"] as const;

export default function Explorer() {
  const [f, setF] = useState<Record<string, string>>({ status: "running" });
  useEffect(() => {
    const q = new URLSearchParams(location.search);
    const init: Record<string, string> = { status: "running" };
    KEYS.forEach((k) => { const v = q.get(k); if (v !== null) init[k] = v; });
    setF(init);
  }, []);
  const qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v)).toString();
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const type = nameIn(f.process ?? "", procs ?? [], (p) => p.id) ?? f.process; // rights and the choice go by the name
  const { data, error } = useLoad(() => api.get<Row[]>(`/api/monitor/cases?${qs}`), [qs]);
  const set = (k: string, v: string) => setF({ ...f, [k]: v });
  const extra = (["version", "node", "stage", "assignee"] as const).filter((k) => f[k]);
  // what the links of the overview ask for, by name and never by its key
  const chosen = (k: string) => (k === "stage" ? nameWords(data?.[0]?.stageName) : k === "assignee" ? data?.find((x) => x.who)?.who : undefined) || t("the chosen one");
  return (
    <Page title={t("Cases")} actions={(!f.process || procs) && <ExportCases filter={{ process: type, stage: f.stage, status: f.status, assignee: f.assignee, sla: f.sla === "overdue" ? "overdue" : undefined, q: f.q }} title={t("Cases")} />}>
      <div className="filters">
        <input placeholder={t("Case no. or title")} value={f.q ?? ""} onChange={(e) => set("q", e.target.value)} style={{ maxWidth: 240 }} />
        <Dropdown placeholder={t("All case types")} value={type} onChange={(v) => set("process", v)} options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} />
        <Dropdown value={f.status} onChange={(v) => set("status", v)} placeholder={t("All statuses")}
          options={[{ value: "running", label: t("In progress") }, { value: "completed", label: t("Completed") }, { value: "cancelled", label: t("Cancelled") }, { value: "failed", label: t("Failed") }]} />
        <Dropdown value={f.sla} onChange={(v) => set("sla", v)} placeholder={t("Any SLA")} options={[{ value: "overdue", label: t("Overdue") }, { value: "incident", label: t("With an incident") }]} />
      </div>
      {extra.length > 0 && (
        <div className="filters">
          {extra.map((k) => <button key={k} className="btn-s" onClick={() => set(k, "")}>{t(k === "node" ? "Step" : k === "version" ? "Version" : k === "stage" ? "Stage" : "Assignee")}: {chosen(k)} ×</button>)}
        </div>
      )}
      <Err e={error} />
      {data?.length ? (
        <div className="tbl-fit"><table className="tbl st">
          <thead><tr><th>{t("Case")}</th><th>{t("Stage")}</th><th>{t("Waiting at")}</th><th>{t("Assignee")}</th><th>{t("Due")}</th><th>{t("Status")}</th></tr></thead>
          <tbody>{data.map((c) => (
            <tr key={c.id} className={c.overdue || c.incident ? "late" : ""}>
              <td><Link href={`/ops/cases/${c.id}`}>{c.title || c.number}</Link><div className="small muted">{c.number}</div></td>
              <td>{nameWords(c.stageName || c.stage) || "-"}</td><td>{(c.steps ?? []).join(", ") || "-"}{c.incident && <div className="small late-t">{t("Incident")}</div>}</td>
              <td>{c.who || <span className="muted">{t("Nobody yet")}</span>}</td><td className={"nw" + (c.overdue ? " late-t" : "")}>{dt(c.dueAt)}</td><td><Status s={c.status} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      ) : data && <Nothing title={t("No case fits this choice")} actions={<button type="button" className="btn-o" onClick={() => setF({ status: "running" })}>{t("Show all cases in progress")}</button>}>{t("Choose another status or case type, or clear the words.")}</Nothing>}
      {data && data.length >= 500 && <div className="small muted mt">{t("Showing the first 500 cases; narrow the filters")}</div>}
    </Page>
  );
}
