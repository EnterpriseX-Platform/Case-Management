"use client";
// One report template: run it for a period, export PDF / Excel, and (its
// owner and administrators) edit its case type, filters, columns, grouping, totals and schedule.
import Link from "@/components/TLink";
import { useParams, useRouter } from "@/lib/nav";
import { useEffect, useState } from "react";
import { api, ProcessDef } from "@/lib/api";
import { showDate } from "@lowcode/ui/DateInput";
import { useMyAccess, mayTake } from "@/lib/access";
import { dt, fieldValue, th } from "@lowcode/core/format";
import { fiscal, t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { has, useSession } from "@/lib/useSession";
import Dropdown from "@lowcode/ui/Dropdown";
import { ExportColumn } from "@/components/ExportCases";
import { Err, Field } from "@/components/ui";
import TimePicker from "@/components/obs/TimePicker";
import { TimeRange } from "@/lib/logql";
import { DATES, Report, timeGroup, timeOf, UNITS } from "@lowcode/dashboards/model";
import { dashFields, RuleList, Subject } from "@lowcode/ui/RuleList";
import { groupName } from "@lowcode/dashboards/words";
import { GROUPS, numberOf, PERIODS, ReportRun, ReportTemplate } from "../model";
import { DocReport } from "../parts/DocReport";
import Schedule from "../parts/Schedule";
import { Versions } from "@/components/Kept";
import { useDialog } from "@lowcode/ui/useDialog";
import { roleOptions } from "@/lib/rolenames";

/** What a line can be grouped by and filtered on besides the case data. */
const RULES = new Set(["processKey", "stage", "status", "fiscalYear"]);

const fmt = (v: unknown, run: ReportRun, col: number, key = ""): string => {
  if (v == null || v === "") return "—";
  if (key === "fiscalYear") return fiscal(String(v));
  if (typeof v === "number") return fieldValue(v, numberOf(run, col));
  if (key === "status") return th(String(v));
  if (typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v)) return showDate(v);
  if (typeof v === "string" && /^\d{4}-\d{2}-\d{2}T/.test(v)) return dt(v);
  return String(v);
};

export default function ReportPage() {
  const { id } = useParams<{ id: string }>();
  const { data, error } = useLoad(() => api.get<ReportTemplate>(`/api/report-templates/${id}`), [id]);
  if (!data) return <div className="page"><Err e={error} /></div>;
  return data.kind === "document" ? <DocReport key={id} first={data} /> : <TableReport key={id} id={id} loaded={data} />;
}

function TableReport({ id, loaded }: { id: string; loaded: ReportTemplate }) {
  const r = useRouter();
  const s = useSession();
  const acc = useMyAccess();
  const dlg = useDialog();
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: cols } = useLoad(() => api.get<ExportColumn[]>("/api/exports/columns"));
  const { data: subs } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields").catch(() => [] as Subject[]));
  const { data: roleNames } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const [tpl, setTpl] = useState<ReportTemplate>(loaded);
  const [edit, setEdit] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [range, setRange] = useState<TimeRange>({ from: loaded.from || "now-30d", to: loaded.to || "now" });
  const [run, setRun] = useState<ReportRun | null>(null);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();

  useEffect(() => { if (new URLSearchParams(location.search).get("edit") === "1") setEdit(true); }, []);
  const q = new URLSearchParams({ from: range.from, to: range.to }).toString();
  useEffect(() => {
    let dead = false;
    const p = edit ? api.post<ReportRun>(`/api/report-templates/preview/run?${q}`, tpl) : api.post<ReportRun>(`/api/report-templates/${id}/run?${q}`);
    p.then((x) => { if (!dead) { setRun(x); setE(undefined); } }).catch((x) => !dead && setE(x.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [JSON.stringify(tpl), q, edit]);

  const mayEdit = !!s && (tpl.owner === s.id || has(s, "cm:admin")) && (has(s, "cm:admin") || acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage");
  const upd = (p: Partial<ReportTemplate>) => { setTpl({ ...tpl, ...p }); setDirty(true); };
  const colOpts = (cols ?? []).map((c) => ({ value: c.key, label: c.label }));
  const numOpts = (cols ?? []).filter((c) => c.numeric && tpl.columns.includes(c.key)).map((c) => ({ value: c.key, label: c.label }));
  const fields = dashFields(subs ?? [], tpl.process, false), dateFields = fields.filter((f) => f.type === "date");
  const time = timeOf(tpl.groupBy), group = time?.date ?? tpl.groupBy ?? "";
  const isDate = (v: string) => v === "created" || v === "closed" || dateFields.some((f) => f.value === v);
  const groupOpts = [...GROUPS.map((g) => ({ value: g.value, label: t(g.label) })),
    ...(cols ?? []).filter((c) => c.key === "organisation" || c.key.startsWith("data.")).map((c) => ({ value: c.key, label: c.label, hint: t("Case data") }))];
  const save = () => api.put<ReportTemplate>(`/api/report-templates/${id}`, tpl).then((x) => { setTpl(x); setDirty(false); setMsg(t("Saved")); }).catch((x) => setE(x.message));
  const copy = () => api.post<ReportTemplate>(`/api/report-templates/${id}/copy`, { name: `${tpl.name} (${t("copy")})` }).then((x) => r.push(`/dashboards/reports/${x.id}?edit=1`)).catch((x) => setE(x.message));
  const back = async (to: number, at: string) => {
    if (await dlg.confirm(`${t("Go back to the version of")} ${at}?`, { ok: t("Go back"), body: t("The one there now is kept in the list.") })) api.post<ReportTemplate>(`/api/report-templates/${id}/back`, { rev: tpl.rev, to }).then((x) => { setTpl(x); setDirty(false); setMsg(t("Saved")); }).catch((x) => setE(x.message));
  };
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
          {mayTake(acc, "print", tpl.process) && <button className="btn-s" onClick={() => download("pdf")}>{t("PDF")}</button>}
          {mayTake(acc, "export", tpl.process) && <button className="btn-s" onClick={() => download("xlsx")}>{t("Excel")}</button>}
          {mayEdit && <div className="fb-seg"><button className={!edit ? "on" : ""} onClick={() => setEdit(false)}>{t("View")}</button><button className={edit ? "on" : ""} onClick={() => setEdit(true)}>{t("Edit")}</button></div>}
          {edit && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}
        </div>
      </div>
      {tpl.description && !edit && <p className="muted">{tpl.description}</p>}
      <Err e={e} />
      {dlg.node}
      <div className={edit ? "rp-split" : ""}>
        <div className="rp-main">{run && <RunView run={run} />}</div>
        {edit && (
          <aside className="db-side rp-side">
            <Field label={t("Description")}><input value={tpl.description ?? ""} onChange={(x) => upd({ description: x.target.value || undefined })} /></Field>
            <Field label={t("Case type")}><Dropdown options={[{ value: "", label: t("All case types") }, ...(procs ?? []).map((p) => ({ value: p.key, label: p.name }))]} value={tpl.process ?? ""} onChange={(v: string) => upd({ process: v || undefined })} /></Field>
            <Field label={t("Default period")}><Dropdown allowCustom options={PERIODS.map((p) => ({ value: p.value, label: t(p.label) }))} value={tpl.from ?? "now-30d"} onChange={(v: string) => { upd({ from: v, to: "now" }); setRange({ from: v, to: "now" }); }} /></Field>
            <Field label={t("Period applies to")}><Dropdown options={[...DATES.slice(0, 2).map((x) => ({ ...x, label: t(x.label) })), { value: "updated", label: t("Last updated") }, ...dateFields]} value={tpl.dateField || "created"} onChange={(v: string) => upd({ dateField: v === "created" ? undefined : v })} /></Field>
            <Field label={t("Columns")}><Dropdown multiple options={colOpts} value={tpl.columns} onChange={(v: string[]) => upd({ columns: v, totals: (tpl.totals ?? []).filter((x) => v.includes(x)) })} /></Field>
            <Field label={t("Group by")}><Dropdown options={groupOpts} value={group} onChange={(v: string) => upd({ groupBy: !v ? undefined : isDate(v) ? timeGroup(v, time?.unit ?? "month") : v })} /></Field>
            {isDate(group) && <Dropdown options={UNITS.map((u) => ({ ...u, label: t(u.label) }))} value={time?.unit ?? "day"} onChange={(u: string) => upd({ groupBy: timeGroup(group, u) })} />}
            <Field label={t("Totals")}><Dropdown multiple placeholder={numOpts.length ? t("Case count only") : t("Case count only")} options={numOpts} value={tpl.totals ?? []} onChange={(v: string[]) => upd({ totals: v })} /></Field>
            <div className="fb-prop"><span>{t("Only where")}</span><RuleList rules={tpl.where} fields={fields.filter((f) => RULES.has(f.value) || f.value.startsWith("data."))} onChange={(where) => upd({ where })} /></div>
            <Field label={t("Shared with")}><Dropdown multiple placeholder={t("Only you")} options={roleOptions([...(roleNames ?? []), ...(tpl.roles ?? [])])} value={tpl.roles ?? []} onChange={(v: string[]) => upd({ roles: v })} /></Field>
            <Schedule r={tpl.schedule} onChange={(x) => upd({ schedule: x })} canSend={!dirty} id={id} />
            <Versions kind="report" id={id} rev={tpl.rev} onBack={back} />
            <div className="mt"><button className="btn-s" onClick={copy}>{t("Duplicate")}</button><button className="btn-s danger" onClick={remove}>{t("Delete report")}</button></div>
          </aside>
        )}
      </div>
    </div>
  );
}

function RunView({ run }: { run: ReportRun }) {
  const grouped = !!run.groupBy, of = (i: number) => run.totalAt?.[i] ?? run.columns.indexOf(run.totals[i]); // the column a total adds up
  return (
    <>
      <div className="small muted">{dt(run.from)} – {dt(run.to)}, {run.count} {t("cases")}{run.note ? `, ${run.note}` : ""}</div>
      {(grouped || run.totals.length > 0) && (
        <table className="tbl mt">
          <thead><tr><th>{run.groupLabel || t("Group")}</th><th className="r">{t("Cases")}</th>{run.totals.map((x) => <th key={x} className="r">{x}</th>)}</tr></thead>
          <tbody>
            {run.groups.map((g) => <tr key={g.key}><td>{groupName(run.groupBy, g.key || "—")}</td><td className="r">{g.count}</td>{g.sums.map((v, i) => <td key={i} className="r">{fmt(v, run, of(i))}</td>)}</tr>)}
            <tr className="rp-total"><td>{t("Total")}</td><td className="r">{run.count}</td>{run.sums.map((v, i) => <td key={i} className="r">{fmt(v, run, of(i))}</td>)}</tr>
          </tbody>
        </table>
      )}
      {run.groups.filter((g) => g.rows.length).map((g) => (
        <section key={g.key} className="mt">
          {grouped && <h3 className="rp-gh">{run.groupLabel}: {groupName(run.groupBy, g.key || "—")} <span className="muted small">({g.count})</span></h3>}
          <div className="db-scroll"><table className="tbl">
            <thead><tr>{run.columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
            <tbody>{g.rows.slice(0, 500).map((row, i) => <tr key={i}>{row.map((v, j) => <td key={j}>{run.keys?.[j] === "number" && g.ids?.[i] ? <Link href={`/cases/${g.ids[i]}`}>{fmt(v, run, j)}</Link> : fmt(v, run, j, run.keys?.[j])}</td>)}</tr>)}</tbody>
          </table></div>
          {g.rows.length > 500 && <div className="small muted">{g.rows.length - 500} {t("more rows in the export")}</div>}
        </section>
      ))}
    </>
  );
}
