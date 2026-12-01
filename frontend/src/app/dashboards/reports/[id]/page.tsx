"use client";
// One report template: run it for a period, export PDF / Excel, and (admins)
// edit its case type, filters, columns, grouping, totals and schedule.
import Link from "@/components/TLink";
import { useParams, useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, ProcessDef } from "@/lib/api";
import { dt } from "@/lib/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { has, useSession } from "@/lib/useSession";
import Dropdown from "@/components/Dropdown";
import { ExportColumn } from "@/components/ExportCases";
import { Err, Field } from "@/components/ui";
import TimePicker from "@/components/obs/TimePicker";
import { TimeRange } from "@/lib/logql";
import type { Report, Rule } from "../../model";
import { GROUPS, PERIODS, ReportRun, ReportTemplate } from "../model";

const OPS = [{ value: "eq", label: "=" }, { value: "ne", label: "≠" }, { value: "gt", label: ">" }, { value: "gte", label: "≥" }, { value: "lt", label: "<" }, { value: "lte", label: "≤" }, { value: "in", label: "is one of" }, { value: "contains", label: "contains" }, { value: "filled", label: "is filled" }, { value: "empty", label: "is empty" }];
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

const fmt = (v: unknown): string => {
  if (v == null || v === "") return "—";
  if (typeof v === "number") return v.toLocaleString("en-US", { maximumFractionDigits: 2 });
  if (typeof v === "string" && /^\d{4}-\d{2}-\d{2}T/.test(v)) return dt(v);
  return String(v);
};

export default function ReportPage() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter();
  const s = useSession();
  const admin = has(s, "cm:admin");
  const { data: loaded, error } = useLoad(() => api.get<ReportTemplate>(`/api/report-templates/${id}`), [id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: cols } = useLoad(() => api.get<ExportColumn[]>("/api/exports/columns"));
  const { data: roleNames } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const [tpl, setTpl] = useState<ReportTemplate | null>(null);
  const [edit, setEdit] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [range, setRange] = useState<TimeRange>({ from: "now-7d", to: "now" });
  const [run, setRun] = useState<ReportRun | null>(null);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();

  useEffect(() => { if (loaded) { setTpl(loaded); setRange({ from: loaded.from || "now-30d", to: loaded.to || "now" }); } }, [loaded]);
  useEffect(() => { if (new URLSearchParams(location.search).get("edit") === "1") setEdit(true); }, []);
  const q = new URLSearchParams({ from: range.from, to: range.to }).toString();
  useEffect(() => {
    if (!tpl) return;
    let dead = false;
    const p = edit ? api.post<ReportRun>(`/api/report-templates/preview/run?${q}`, tpl) : api.post<ReportRun>(`/api/report-templates/${id}/run?${q}`);
    p.then((x) => { if (!dead) { setRun(x); setE(undefined); } }).catch((x) => !dead && setE(x.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [JSON.stringify(tpl), q, edit]);

  if (!tpl) return <div className="page"><Err e={error} /></div>;
  const upd = (p: Partial<ReportTemplate>) => { setTpl({ ...tpl, ...p }); setDirty(true); };
  const colOpts = (cols ?? []).map((c) => ({ value: c.key, label: c.label }));
  const numOpts = (cols ?? []).filter((c) => c.numeric && tpl.columns.includes(c.key)).map((c) => ({ value: c.key, label: c.label }));
  const groupOpts = [...GROUPS.map((g) => ({ value: g.value, label: t(g.label) })),
    ...(cols ?? []).filter((c) => c.key === "organisation" || c.key.startsWith("data.")).map((c) => ({ value: c.key, label: c.label, hint: t("Case data") }))];
  const save = () => api.put<ReportTemplate>(`/api/report-templates/${id}`, tpl).then((x) => { setTpl(x); setDirty(false); setMsg(t("Saved")); }).catch((x) => setE(x.message));
  const remove = () => api.del(`/api/report-templates/${id}`).then(() => r.push("/dashboards/reports")).catch((x) => setE(x.message));
  const download = (format: string) => {
    setMsg(t("Preparing…"));
    const path = `/api/report-templates/${edit ? "preview" : id}/run?${q}&format=${format}`;
    api.download(path, edit ? tpl : {}).then(() => setMsg(undefined)).catch((x) => { setMsg(undefined); setE(x.message); });
  };

  return (
    <div className="page">
      <div className="crumb"><Link href="/dashboards/reports">{t("Reports")}</Link></div>
      <div className="page-head">
        {edit ? <input className="fb-name" value={tpl.name} onChange={(x) => upd({ name: x.target.value })} aria-label={t("Report name")} /> : <h1>{tpl.name}</h1>}
        <div className="actions">
          {msg && <span className="small th-ok">{msg}</span>}
          <TimePicker value={range} onChange={setRange} />
          <button className="btn-s" onClick={() => download("pdf")}>{t("PDF")}</button>
          <button className="btn-s" onClick={() => download("xlsx")}>{t("Excel")}</button>
          {admin && <div className="fb-seg"><button className={!edit ? "on" : ""} onClick={() => setEdit(false)}>{t("View")}</button><button className={edit ? "on" : ""} onClick={() => setEdit(true)}>{t("Edit")}</button></div>}
          {edit && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}
        </div>
      </div>
      {tpl.description && !edit && <p className="muted">{tpl.description}</p>}
      <Err e={error ?? e} />
      <div className={edit ? "rp-split" : ""}>
        <div className="rp-main">{run && <RunView run={run} />}</div>
        {edit && (
          <aside className="db-side rp-side">
            <Field label={t("Description")}><input value={tpl.description ?? ""} onChange={(x) => upd({ description: x.target.value || undefined })} /></Field>
            <Field label={t("Case type")}><Dropdown options={[{ value: "", label: t("All case types") }, ...(procs ?? []).map((p) => ({ value: p.key, label: p.name }))]} value={tpl.process ?? ""} onChange={(v: string) => upd({ process: v || undefined })} /></Field>
            <Field label={t("Default period")}><Dropdown allowCustom options={PERIODS.map((p) => ({ value: p.value, label: t(p.label) }))} value={tpl.from ?? "now-30d"} onChange={(v: string) => { upd({ from: v, to: "now" }); setRange({ from: v, to: "now" }); }} /></Field>
            <Field label={t("Period applies to")}><Dropdown options={[{ value: "created", label: t("Opened") }, { value: "updated", label: t("Last updated") }]} value={tpl.dateField || "created"} onChange={(v: string) => upd({ dateField: v === "created" ? undefined : v })} /></Field>
            <Field label={t("Columns")}><Dropdown multiple options={colOpts} value={tpl.columns} onChange={(v: string[]) => upd({ columns: v, totals: (tpl.totals ?? []).filter((x) => v.includes(x)) })} /></Field>
            <Field label={t("Group by")}><Dropdown options={groupOpts} value={tpl.groupBy ?? ""} onChange={(v: string) => upd({ groupBy: v || undefined })} /></Field>
            <Field label={t("Totals")}><Dropdown multiple placeholder={numOpts.length ? t("Case count only") : t("Case count only")} options={numOpts} value={tpl.totals ?? []} onChange={(v: string[]) => upd({ totals: v })} /></Field>
            <Field label={t("Only where")}>
              <Rules rules={tpl.where ?? []} fields={[{ value: "processKey", label: t("Case type") }, { value: "stage", label: t("Stage") }, { value: "status", label: t("Status") }, ...colOpts.filter((c) => c.value.startsWith("data.") || c.value === "organisation")]}
                onChange={(w) => upd({ where: w.length ? w : undefined })} />
            </Field>
            <Field label={t("Shared with")}><Dropdown multiple placeholder={t("Administrators only")} options={(roleNames ?? []).map((x) => ({ value: x, label: x }))} value={tpl.roles ?? []} onChange={(v: string[]) => upd({ roles: v })} /></Field>
            <Schedule r={tpl.schedule} onChange={(x) => upd({ schedule: x })} canSend={!dirty} id={id} />
            <div className="mt"><button className="btn-s danger" onClick={remove}>{t("Delete report")}</button></div>
          </aside>
        )}
      </div>
    </div>
  );
}

function RunView({ run }: { run: ReportRun }) {
  const grouped = !!run.groupBy;
  return (
    <>
      <div className="small muted">{dt(run.from)} – {dt(run.to)} · {run.count} {t("cases")}{run.note ? ` · ${run.note}` : ""}</div>
      {(grouped || run.totals.length > 0) && (
        <table className="tbl mt">
          <thead><tr><th>{run.groupLabel || t("Group")}</th><th className="r">{t("Cases")}</th>{run.totals.map((x) => <th key={x} className="r">{x}</th>)}</tr></thead>
          <tbody>
            {run.groups.map((g) => <tr key={g.key}><td>{g.key || "—"}</td><td className="r">{g.count}</td>{g.sums.map((v, i) => <td key={i} className="r">{fmt(v)}</td>)}</tr>)}
            <tr className="rp-total"><td>{t("Total")}</td><td className="r">{run.count}</td>{run.sums.map((v, i) => <td key={i} className="r">{fmt(v)}</td>)}</tr>
          </tbody>
        </table>
      )}
      {run.groups.filter((g) => g.rows.length).map((g) => (
        <section key={g.key} className="mt">
          {grouped && <h3 className="rp-gh">{run.groupLabel}: {g.key} <span className="muted small">({g.count})</span></h3>}
          <div className="db-scroll"><table className="tbl">
            <thead><tr>{run.columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
            <tbody>{g.rows.slice(0, 500).map((row, i) => <tr key={i}>{row.map((v, j) => <td key={j}>{fmt(v)}</td>)}</tr>)}</tbody>
          </table></div>
          {g.rows.length > 500 && <div className="small muted">{g.rows.length - 500} {t("more rows in the export")}</div>}
        </section>
      ))}
    </>
  );
}

function Rules({ rules, fields, onChange }: { rules: Rule[]; fields: { value: string; label: string }[]; onChange: (r: Rule[]) => void }) {
  const set = (i: number, p: Partial<Rule>) => onChange(rules.map((x, j) => (j === i ? { ...x, ...p } : x)));
  return (
    <div className="rp-rules">
      {rules.map((x, i) => (
        <div key={i} className="pe-row">
          <Dropdown options={fields} value={x.field} onChange={(v: string) => set(i, { field: v })} />
          <Dropdown options={OPS.map((o) => ({ value: o.value, label: t(o.label) }))} value={x.op} onChange={(v: string) => set(i, { op: v as Rule["op"] })} />
          {x.op !== "filled" && x.op !== "empty" && <input value={x.value ?? ""} onChange={(e) => set(i, { value: e.target.value })} aria-label={t("Value")} />}
          <button className="btn-s" aria-label={t("Remove")} onClick={() => onChange(rules.filter((_, j) => j !== i))}>×</button>
        </div>
      ))}
      <button className="link" onClick={() => onChange([...rules, { field: fields[0]?.value ?? "status", op: "eq", value: "" } as Rule])}>+ {t("Condition")}</button>
    </div>
  );
}

function Schedule({ r: r0, onChange, canSend, id }: { r?: Report; onChange: (r: Report | undefined) => void; canSend: boolean; id: string }) {
  const r: Report = r0 ?? { enabled: false, every: "daily", at: "08:00", weekday: 1, emails: [], formats: ["pdf", "xlsx"] };
  const set = (p: Partial<Report>) => onChange({ ...r, ...p });
  const [msg, setMsg] = useState<string>();
  return (
    <>
      <h3>{t("Schedule")}</h3>
      <button type="button" className="fb-toggle" onClick={() => set({ enabled: !r.enabled })}><span>{t("E-mail this report")}</span><i className={r.enabled ? "on" : ""} /></button>
      {r.enabled && <div className="db-vared">
        <div className="pe-row">
          <Dropdown options={[{ value: "daily", label: t("Every day") }, { value: "weekly", label: t("Every week") }, { value: "monthly", label: t("Every month") }]} value={r.every} onChange={(v: string) => set({ every: v })} />
          {r.every === "weekly" && <Dropdown options={DAYS.map((x, i) => ({ value: String(i), label: t(x) }))} value={String(r.weekday ?? 1)} onChange={(v: string) => set({ weekday: Number(v) })} />}
          {r.every === "monthly" && <Dropdown options={Array.from({ length: 28 }, (_, i) => ({ value: String(i + 1), label: `${t("Day")} ${i + 1}` }))} value={String(r.day ?? 1)} onChange={(v: string) => set({ day: Number(v) })} />}
          <Dropdown allowCustom options={["06:00", "07:00", "08:00", "09:00", "12:00", "17:00", "18:00"].map((x) => ({ value: x, label: x }))} value={r.at ?? "08:00"} onChange={(v: string) => set({ at: v })} />
        </div>
        <input value={r.emails.join(", ")} placeholder="name@example.com, team@example.com" onChange={(x) => set({ emails: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} aria-label={t("Send to")} />
        <Dropdown multiple placeholder={t("No attachments")} options={[{ value: "pdf", label: t("Attach PDF") }, { value: "xlsx", label: t("Attach Excel") }]} value={r.formats ?? []} onChange={(v: string[]) => set({ formats: v })} />
        <input value={r.subject ?? ""} placeholder={t("Subject")} onChange={(x) => set({ subject: x.target.value || undefined })} aria-label={t("Subject")} />
        <div className="pe-row">{r.lastSent && <span className="small muted">{t("Last sent")} {dt(r.lastSent)}</span>}<span className="fb-sp" />
          <button className="btn-s" disabled={!canSend || !r.emails.length} onClick={() => api.post(`/api/report-templates/${id}/send`).then(() => setMsg(t("Queued"))).catch((x) => setMsg(x.message))}>{t("Send now")}</button></div>
        {msg && <span className="small">{msg}</span>}
      </div>}
    </>
  );
}
