"use client";
// Dashboard: view, or edit with a widget panel. Widgets are queried by the
// server, which counts only what the viewer's access allows.
import { t } from "@/lib/i18n";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { api, DataFieldDef, ProcessDef, Queue, UserProfile } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { useDialog } from "@/components/useDialog";
import Dropdown from "@/components/Dropdown";
import { GroupedBars, Lines, StackBar } from "@/components/Charts";
import { Err } from "@/components/ui";
import { AGGS, Dash, Measure, Result, Rule, Widget, WIDGET_TYPES } from "../model";

const COLORS = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)", "var(--series-5)"];
const PERIODS = [7, 30, 90, 365];
const OPS = [{ value: "eq", label: "=" }, { value: "ne", label: "≠" }, { value: "gt", label: ">" }, { value: "gte", label: "≥" }, { value: "lt", label: "<" }, { value: "lte", label: "≤" }, { value: "in", label: "is one of" }, { value: "contains", label: "contains" }, { value: "filled", label: "is filled" }, { value: "empty", label: "is empty" }];
const WIDTHS = [{ v: 3, l: "¼" }, { v: 4, l: "⅓" }, { v: 6, l: "½" }, { v: 8, l: "⅔" }, { v: 12, l: "1" }];

export default function DashboardPage() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter();
  const s = useSession();
  const acc = useMyAccess();
  const dlg = useDialog();
  const { data: loaded, error } = useLoad(() => api.get<Dash>(`/api/dashboards/${id}`), [id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: fields } = useLoad(() => api.get<DataFieldDef[]>("/api/work/fields").catch(() => [] as DataFieldDef[]));
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => [] as UserProfile[]));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  const [d, setD] = useState<Dash | null>(null);
  const [edit, setEdit] = useState(false);
  const [sel, setSel] = useState(-1);
  const [dirty, setDirty] = useState(false);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [days, setDays] = useState(30);
  const [proc, setProc] = useState("");
  const [tick, setTick] = useState(0);
  useEffect(() => { if (loaded) { setD(loaded); setDays(loaded.days || 30); setProc(loaded.process ?? ""); } }, [loaded]);
  useEffect(() => { if (typeof window !== "undefined" && new URLSearchParams(location.search).get("edit") === "1") setEdit(true); }, []);
  useEffect(() => {
    if (!d?.refresh || edit) return;
    const h = setInterval(() => setTick((x) => x + 1), Math.max(30, d.refresh) * 1000);
    return () => clearInterval(h);
  }, [d?.refresh, edit]);
  const canEdit = !!d && !!s && (d.owner === s.id || (s.roles ?? []).includes("cm:admin")) && (acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage");
  const roles = useMemo(() => Array.from(new Set([...(users ?? []).flatMap((u) => u.roles ?? []), ...(queues ?? []).flatMap((q) => q.roles ?? [])].filter((x) => x && !x.startsWith("queue:")))).sort(), [users, queues]);
  if (!d) return <div className="page"><Err e={error} /></div>;
  const upd = (p: Partial<Dash>) => { setD({ ...d, ...p }); setDirty(true); setMsg(undefined); };
  const updW = (i: number, p: Partial<Widget>) => upd({ widgets: d.widgets.map((w, j) => (j === i ? { ...w, ...p } : w)) });
  const add = (type: string) => {
    const w: Widget = { type, title: t(WIDGET_TYPES.find((x) => x.value === type)!.label), w: type === "chart" ? 8 : 6,
      ...(type === "chart" ? { groupBy: "created.week", chart: "bars", measures: [{ label: "Cases", agg: "count" }] } : {}),
      ...(type === "figures" ? { measures: [{ label: "Cases", agg: "count" }] } : {}),
      ...(type === "pivot" ? { groupBy: "stage", splitBy: "processKey", measures: [{ label: "Cases", agg: "count" }] } : {}),
      ...(type === "work" || type === "cases" ? { limit: 10 } : {}), ...(type === "text" ? { text: "" } : {}) };
    upd({ widgets: [...d.widgets, w] }); setSel(d.widgets.length);
  };
  const move = (i: number, dir: number) => {
    const j = i + dir; if (j < 0 || j >= d.widgets.length) return;
    const n = d.widgets.slice(); [n[i], n[j]] = [n[j], n[i]]; upd({ widgets: n }); setSel(j);
  };
  const save = () => api.put<Dash>(`/api/dashboards/${d.id}`, { ...d, days, process: proc || undefined })
    .then((x) => { setD(x); setDirty(false); setMsg(t("Saved")); setTick((k) => k + 1); }).catch((x) => setE(x.message));
  const remove = async () => {
    if (await dlg.confirm(`${t("Delete dashboard")}: ${d.name}`, { ok: t("Delete"), danger: true })) api.del(`/api/dashboards/${d.id}`).then(() => r.push("/dashboards")).catch((x) => setE(x.message));
  };
  const cur = d.widgets[sel];
  const filter = { days, process: proc || undefined, where: d.where };
  const caseFieldOpts = [
    { value: "processKey", label: t("Case type") }, { value: "stage", label: t("Stage") }, { value: "status", label: t("Status") }, { value: "createdBy", label: t("Opened by") },
    ...(fields ?? []).map((f) => ({ value: "data." + f.key, label: f.label, hint: t("Case data") })),
  ];
  const timeOpts = [
    { value: "created.day", label: t("Opened · day") }, { value: "created.week", label: t("Opened · week") }, { value: "created.month", label: t("Opened · month") },
    { value: "closed.day", label: t("Closed · day") }, { value: "closed.week", label: t("Closed · week") }, { value: "closed.month", label: t("Closed · month") },
  ];
  const workFieldOpts = [{ value: "step", label: t("Step") }, { value: "assignee", label: t("Assignee") }, { value: "role", label: t("Role or queue") }, { value: "sla", label: "SLA" }, ...caseFieldOpts];
  const isWork = (w?: Widget) => w?.type === "work" || w?.type === "sla" || w?.source === "work";
  const numberOpts = (w?: Widget) => [
    ...(isWork(w) ? [{ value: "lateDays", label: t("Days late") }, { value: "urgency", label: t("Urgency") }, { value: "ageHours", label: t("Age (hours)") }]
      : [{ value: "cycleDays", label: t("Days to close") }, { value: "ageDays", label: t("Age of open cases (days)") }]),
    ...(fields ?? []).filter((f) => f.type === "money" || f.type === "number").map((f) => ({ value: "data." + f.key, label: f.label, hint: t("Case data") })),
  ];

  return (
    <div className={"db" + (edit ? " db-edit" : "")}>
      {dlg.node}
      <div className="db-head">
        {edit ? <input className="fb-name" value={d.name} onChange={(x) => upd({ name: x.target.value })} aria-label={t("Dashboard name")} /> : <h1>{d.name}</h1>}
        <span className="muted small">{d.roles?.length ? `${t("Shared with")} ${d.roles.join(", ")}` : t("Only you")}{d.refresh ? ` · ${t("refresh every")} ${Math.round(d.refresh / 60)} min` : ""}</span>
        <span className="fb-sp" />
        {msg && <span className="small th-ok">{msg}</span>}
        {canEdit && <div className="fb-seg"><button className={!edit ? "on" : ""} onClick={() => { setEdit(false); setSel(-1); }}>{t("View")}</button><button className={edit ? "on" : ""} onClick={() => setEdit(true)}>{t("Edit")}</button></div>}
        {edit && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}
        <Link className="btn-s" href="/dashboards">{t("All dashboards")}</Link>
      </div>
      <Err e={error ?? e} />
      <div className="db-filters">
        <div className="fb-seg">{PERIODS.map((p) => <button key={p} className={days === p ? "on" : ""} onClick={() => { setDays(p); if (edit) setDirty(true); }}>{p === 365 ? t("1 year") : `${p} ${t("days")}`}</button>)}</div>
        <Dropdown placeholder={t("All case types")} options={[{ value: "", label: t("All case types") }, ...(procs ?? []).map((p) => ({ value: p.key, label: p.name }))]} value={proc} onChange={(v) => { setProc(v); if (edit) setDirty(true); }} />
        {(d.where ?? []).map((w, i) => <span key={i} className="wq-chip">{caseFieldOpts.find((o) => o.value === w.field)?.label ?? w.field} {OPS.find((o) => o.value === w.op)?.label} {w.value}{edit && <button aria-label={t("Remove")} onClick={() => upd({ where: (d.where ?? []).filter((_, j) => j !== i) })}>×</button>}</span>)}
        {edit && <AddRule fields={caseFieldOpts} onAdd={(x) => upd({ where: [...(d.where ?? []), x] })} label={t("Dashboard filter")} />}
      </div>
      <div className="db-body">
        <div className="db-board">
          {d.widgets.map((w, i) => (
            <section key={w.id ?? i} className={"db-w" + (sel === i ? " sel" : "")} style={{ gridColumn: `span ${w.w || 6}` }} onClick={() => edit && setSel(i)}>
              <h4>{w.title}</h4>
              <WidgetView w={w} filter={filter} tick={tick} />
            </section>
          ))}
          {!d.widgets.length && <div className="wq-empty" style={{ gridColumn: "span 12" }}>{edit ? t("Add a widget from the panel.") : t("This dashboard has no widgets yet.")}</div>}
        </div>
        {edit && (
          <aside className="db-side">
            <h3>{t("Add widget")}</h3>
            <div className="fb-pal">{WIDGET_TYPES.map((x) => <button key={x.value} onClick={() => add(x.value)}>{t(x.label)}</button>)}</div>
            {cur ? (
              <div className="db-props">
                <div className="fb-selbar"><b>{cur.title || "—"}</b><span className="fb-sp" />
                  <button className="btn-s" aria-label={t("Move earlier")} onClick={() => move(sel, -1)}>↑</button>
                  <button className="btn-s" aria-label={t("Move later")} onClick={() => move(sel, 1)}>↓</button>
                  <button className="btn-s danger" onClick={() => { upd({ widgets: d.widgets.filter((_, j) => j !== sel) }); setSel(-1); }}>{t("Remove")}</button></div>
                <label className="fb-prop"><span>{t("Title")}</span><input value={cur.title} onChange={(x) => updW(sel, { title: x.target.value })} /></label>
                <div className="fb-prop"><span>{t("Width")}</span><div className="fb-seg fb-w">{WIDTHS.map((x) => <button key={x.v} className={cur.w === x.v ? "on" : ""} onClick={() => updW(sel, { w: x.v })}>{x.l}</button>)}</div></div>
                {cur.type === "text" && <label className="fb-prop"><span>{t("Text")}</span><textarea rows={5} value={cur.text ?? ""} onChange={(x) => updW(sel, { text: x.target.value })} /></label>}
                {cur.type === "chart" && <div className="fb-prop"><span>{t("Data")}</span><div className="fb-seg">{[{ v: "cases", l: t("Cases") }, { v: "work", l: t("Open work") }].map((x) => <button key={x.v} className={(cur.source ?? "cases") === x.v ? "on" : ""} onClick={() => updW(sel, { source: x.v, groupBy: x.v === "work" ? "step" : "created.week" })}>{x.l}</button>)}</div></div>}
                {["chart", "figures", "pivot"].includes(cur.type) && (
                  <div className="fb-prop"><span>{cur.type === "figures" ? t("Figures") : t("Measures")}</span>
                    {(cur.measures ?? []).map((m, mi) => (
                      <MeasureRow key={mi} m={m} numbers={numberOpts(cur)} fields={isWork(cur) ? workFieldOpts : caseFieldOpts} single={cur.type === "pivot" || !!cur.splitBy}
                        onChange={(p) => updW(sel, { measures: (cur.measures ?? []).map((x, j) => (j === mi ? { ...x, ...p } : x)) })}
                        onRemove={() => updW(sel, { measures: (cur.measures ?? []).filter((_, j) => j !== mi) })} />
                    ))}
                    {!(cur.type === "pivot" || cur.splitBy) && <button className="link" onClick={() => updW(sel, { measures: [...(cur.measures ?? []), { label: t("Cases"), agg: "count" }] })}>+ {cur.type === "figures" ? t("Figure") : t("Measure")}</button>}
                  </div>
                )}
                {["chart", "pivot"].includes(cur.type) && <>
                  <label className="fb-prop"><span>{cur.type === "pivot" ? t("Rows") : t("Group by")}</span>
                    <Dropdown options={[{ value: "", label: "—" }, ...(isWork(cur) ? workFieldOpts : [...timeOpts, ...caseFieldOpts])]} value={cur.groupBy ?? ""} onChange={(v) => updW(sel, { groupBy: v || undefined })} /></label>
                  <label className="fb-prop"><span>{cur.type === "pivot" ? t("Columns") : t("Split by")}</span>
                    <Dropdown options={[{ value: "", label: "—" }, ...(isWork(cur) ? workFieldOpts : caseFieldOpts)]} value={cur.splitBy ?? ""} onChange={(v) => updW(sel, { splitBy: v || undefined })} /></label>
                </>}
                {cur.type === "chart" && <div className="fb-prop"><span>{t("Show as")}</span><div className="fb-seg">{[{ v: "bars", l: t("Bars") }, { v: "lines", l: t("Lines") }, { v: "table", l: t("Table") }].map((x) => <button key={x.v} className={(cur.chart ?? "bars") === x.v ? "on" : ""} onClick={() => updW(sel, { chart: x.v })}>{x.l}</button>)}</div></div>}
                {cur.type === "figures" && <button type="button" className="fb-toggle" onClick={() => updW(sel, { compare: !cur.compare })}><span>{t("Compare with the previous period")}</span><i className={cur.compare ? "on" : ""} /></button>}
                {["cases", "work", "chart", "pivot"].includes(cur.type) && <label className="fb-prop"><span>{t("Rows shown")}</span><input inputMode="numeric" value={cur.limit ?? ""} placeholder={cur.type === "chart" || cur.type === "pivot" ? "50" : "20"} onChange={(x) => updW(sel, { limit: x.target.value === "" ? undefined : Number(x.target.value) })} /></label>}
                {cur.type !== "text" && <div className="fb-prop"><span>{t("Only where")}</span>
                  {(cur.where ?? []).map((w, wi) => <span key={wi} className="wq-chip">{(isWork(cur) ? workFieldOpts : caseFieldOpts).find((o) => o.value === w.field)?.label ?? w.field} {OPS.find((o) => o.value === w.op)?.label} {w.value}<button aria-label={t("Remove")} onClick={() => updW(sel, { where: (cur.where ?? []).filter((_, j) => j !== wi) })}>×</button></span>)}
                  <AddRule fields={isWork(cur) ? workFieldOpts : caseFieldOpts} onAdd={(x) => updW(sel, { where: [...(cur.where ?? []), x] })} label={t("Condition")} />
                </div>}
              </div>
            ) : (
              <div className="db-props">
                <h3>{t("Dashboard")}</h3>
                <label className="fb-prop"><span>{t("Share with roles")}</span><Dropdown multiple allowCustom options={roles.map((x) => ({ value: x, label: x }))} value={d.roles ?? []} onChange={(v: any) => upd({ roles: v })} /></label>
                <label className="fb-prop"><span>{t("Refresh")}</span><Dropdown options={[{ value: "0", label: t("Off") }, { value: "60", label: "1 min" }, { value: "300", label: "5 min" }, { value: "900", label: "15 min" }]} value={String(d.refresh ?? 0)} onChange={(v) => upd({ refresh: Number(v) || undefined })} /></label>
                <button className="btn-s danger mt" onClick={remove}>{t("Delete dashboard")}</button>
              </div>
            )}
          </aside>
        )}
      </div>
    </div>
  );
}

function MeasureRow({ m, numbers, fields, single, onChange, onRemove }: { m: Measure; numbers: { value: string; label: string }[]; fields: { value: string; label: string }[]; single: boolean; onChange: (p: Partial<Measure>) => void; onRemove: () => void }) {
  return (
    <div className="db-measure">
      <input value={m.label} onChange={(x) => onChange({ label: x.target.value })} aria-label={t("Label")} />
      <div className="db-mrow">
        <Dropdown options={AGGS.map((a) => ({ ...a, label: t(a.label) }))} value={m.agg} onChange={(v) => onChange({ agg: v, field: v === "count" ? undefined : m.field ?? numbers[0]?.value })} />
        {m.agg !== "count" ? <Dropdown options={numbers} value={m.field} onChange={(v) => onChange({ field: v })} placeholder={t("Of")} /> : <span className="small muted">{t("of items")}</span>}
        {!single && <button className="fb-x" aria-label={t("Remove")} onClick={onRemove}>×</button>}
      </div>
      {(m.where ?? []).map((w, i) => <span key={i} className="wq-chip">{fields.find((o) => o.value === w.field)?.label ?? w.field} {OPS.find((o) => o.value === w.op)?.label} {w.value}<button aria-label={t("Remove")} onClick={() => onChange({ where: (m.where ?? []).filter((_, j) => j !== i) })}>×</button></span>)}
      <AddRule fields={fields} onAdd={(x) => onChange({ where: [...(m.where ?? []), x] })} label={t("Only where")} small />
    </div>
  );
}

function AddRule({ fields, onAdd, label, small }: { fields: { value: string; label: string }[]; onAdd: (r: Rule) => void; label: string; small?: boolean }) {
  const [open, setOpen] = useState(false);
  const [r, setR] = useState<Rule>({ field: "", op: "eq" });
  if (!open) return <button className={"link" + (small ? " small" : "")} onClick={() => setOpen(true)}>+ {label}</button>;
  const needs = !["filled", "empty"].includes(r.op);
  return (
    <div className="db-addrule">
      <Dropdown options={fields} value={r.field} onChange={(v) => setR({ ...r, field: v })} placeholder={t("Field")} />
      <Dropdown options={OPS.map((o) => ({ ...o, label: t(o.label) }))} value={r.op} onChange={(v) => setR({ ...r, op: v })} />
      {needs ? <input value={r.value ?? ""} placeholder={t("Value")} onChange={(x) => setR({ ...r, value: x.target.value })} /> : <span />}
      <button className="btn-s" disabled={!r.field || (needs && !r.value)} onClick={() => { onAdd(r); setR({ field: "", op: "eq" }); setOpen(false); }}>{t("Add")}</button>
      <button className="fb-x" aria-label={t("Cancel")} onClick={() => setOpen(false)}>×</button>
    </div>
  );
}

function WidgetView({ w, filter, tick }: { w: Widget; filter: { days: number; process?: string; where?: Rule[] }; tick: number }) {
  const [res, setRes] = useState<Result | null>(null);
  const [err, setErr] = useState<string>();
  const key = JSON.stringify([w, filter, tick]);
  useEffect(() => {
    if (w.type === "text") return;
    let dead = false;
    api.post<Result>("/api/dashboards/query", { widget: w, filter }).then((x) => { if (!dead) { setRes(x); setErr(undefined); } }).catch((x) => !dead && setErr(x.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  if (w.type === "text") return <div className="db-text">{w.text}</div>;
  if (err) return <div className="small late-t">{err}</div>;
  if (!res) return <div className="db-wait" />;
  if (!res.rows.length) return <div className="small muted">{t("No data for this period")}</div>;
  const fmt = (v: unknown): string => (typeof v === "number" ? v.toLocaleString("en-US", { maximumFractionDigits: 2 }) : v == null || v === "" ? "—" : String(v));
  if (w.type === "sla") {
    const color: Record<string, string> = { "On time": "var(--status-good)", "Past goal": "var(--status-warn)", Overdue: "var(--status-bad)", "No SLA": "var(--status-none)" };
    return <StackBar parts={res.rows.map((r) => ({ key: String(r[0]), label: t(String(r[0])), value: Number(r[1]) || 0, color: color[String(r[0])] }))} />;
  }
  if (w.type === "figures") {
    return (
      <table className="kt-db"><tbody>{res.rows.map((r, i) => {
        const cur = Number(r[1]), prev = r.length > 2 ? Number(r[2]) : NaN;
        const delta = !isNaN(prev) && prev ? Math.round(((cur - prev) / prev) * 100) : null;
        return <tr key={i}><td>{r[0]}</td><td className="r">{fmt(r[1])}{delta !== null && <span className={"small " + (delta >= 0 ? "db-up" : "db-down")}> {delta >= 0 ? "+" : ""}{delta}%</span>}</td></tr>;
      })}</tbody></table>
    );
  }
  if (w.type === "cases" || w.type === "work") {
    const cols = res.columns.filter((c) => c !== "_id");
    return (
      <table className="tbl db-tbl"><thead><tr>{cols.map((c) => <th key={c} className={c === "Days late" ? "r" : ""}>{t(c)}</th>)}</tr></thead>
        <tbody>{res.rows.map((r, i) => <tr key={i} className={w.type === "work" && r[3] ? "late" : ""}>{cols.map((c, j) => <td key={c} className={c === "Days late" ? "r" : ""}>{j === 0 ? <Link href={`/cases/${r[r.length - 1]}`}>{String(r[0])}</Link> : fmt(r[j])}</td>)}</tr>)}</tbody></table>
    );
  }
  const timeline = (w.groupBy ?? "").includes(".");
  if (w.type === "chart" && (w.chart ?? "bars") !== "table" && w.groupBy) {
    const series = res.columns.slice(1).map((c, i) => ({ key: c, label: c, color: COLORS[i % COLORS.length] }));
    const data = res.rows.map((r) => ({ x: String(r[0]), values: Object.fromEntries(series.map((s, i) => [s.key, Number(r[i + 1]) || 0])) }));
    const xl = (x: string) => (timeline && /^\d{4}-\d{2}-\d{2}$/.test(x) ? new Date(x).toLocaleDateString("en-GB", { day: "numeric", month: "short" }) : x.length > 14 ? x.slice(0, 13) + "…" : x);
    return w.chart === "lines" ? <Lines data={data} series={series} xLabel={xl} /> : <GroupedBars data={data} series={series} xLabel={xl} />;
  }
  return (
    <div className="db-scroll"><table className="tbl db-tbl"><thead><tr>{res.columns.map((c, i) => <th key={i} className={i ? "r" : ""}>{i === 0 ? "" : c}</th>)}</tr></thead>
      <tbody>{res.rows.map((r, i) => <tr key={i}>{r.map((v, j) => <td key={j} className={j ? "r" : ""}>{fmt(v)}</td>)}</tr>)}</tbody></table>
      {res.note && <div className="small muted">{res.note}</div>}</div>
  );
}
