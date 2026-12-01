"use client";
// Dashboard: view, or edit with a widget panel. Widgets are queried by the
// server, which counts only what the viewer's access allows.
import { t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { useParams, useRouter } from "@/lib/nav";
import { useEffect, useMemo, useRef, useState } from "react";
import { api, DataFieldDef, ProcessDef, Queue, UserProfile } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { useMyAccess } from "@/lib/access";
import { useSession } from "@/lib/useSession";
import { useDialog } from "@/components/useDialog";
import Dropdown from "@/components/Dropdown";
import { GroupedBars, Lines, StackBar } from "@/components/Charts";
import { Err } from "@/components/ui";
import { AGGS, Annotation, Dash, DashVar, Measure, Pos, Report, Result, Rule, Widget, WIDGET_TYPES } from "../model";
import { interpolate, interpolateText, jsonLine, LabelInfo, LogResult, resolved, TimeRange, VarValues } from "@/lib/logql";
import TimePicker from "@/components/obs/TimePicker";
import { PanelEditor, PanelLinks, PanelView, QueryPanel } from "@/components/obs/Panel";
import { Mark } from "@/components/obs/viz";

const COLORS = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)", "var(--series-5)"];
const OPS = [{ value: "eq", label: "=" }, { value: "ne", label: "≠" }, { value: "gt", label: ">" }, { value: "gte", label: "≥" }, { value: "lt", label: "<" }, { value: "lte", label: "≤" }, { value: "in", label: "is one of" }, { value: "contains", label: "contains" }, { value: "filled", label: "is filled" }, { value: "empty", label: "is empty" }];

export default function DashboardPage() {
  const { id } = useParams<{ id: string }>();
  const r = useRouter();
  const s = useSession();
  const acc = useMyAccess();
  const dlg = useDialog();
  const { data: loaded, error } = useLoad(() => api.get<Dash>(`/api/dashboards/${id}`), [id]);
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: fields } = useLoad(() => api.get<DataFieldDef[]>("/api/work/fields").catch(() => [] as DataFieldDef[]));
  const { data: roleNames } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  const [d, setD] = useState<Dash | null>(null);
  const [edit, setEdit] = useState(false);
  const [sel, setSel] = useState(-1);
  const [panelEdit, setPanelEdit] = useState(-1);
  const [settings, setSettings] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [range, setRange] = useState<TimeRange>({ from: "now-30d", to: "now" });
  const [proc, setProc] = useState("");
  const [tick, setTick] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [varVals, setVarVals] = useState<VarValues>({});
  const [varOpts, setVarOpts] = useState<Record<string, string[]>>({});
  const [marks, setMarks] = useState<Mark[]>([]);
  const [labels, setLabels] = useState<LabelInfo[]>([]);
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const grid = useRef<HTMLDivElement>(null);
  const [drag, setDrag] = useState<{ i: number; mode: "move" | "size"; x0: number; y0: number; pos: Pos } | null>(null);

  useEffect(() => { if (loaded) { setD({ ...loaded, widgets: layout(loaded.widgets) }); setRange({ from: loaded.from || `now-${loaded.days || 30}d`, to: loaded.to || "now" }); setProc(loaded.process ?? ""); setRefresh(loaded.refresh ?? 0); } }, [loaded]);
  useEffect(() => { if (typeof window !== "undefined" && new URLSearchParams(location.search).get("edit") === "1") setEdit(true); }, []);
  useEffect(() => {
    if (!refresh || edit) return;
    const h = setInterval(() => setTick((x) => x + 1), Math.max(5, refresh) * 1000);
    return () => clearInterval(h);
  }, [refresh, edit]);
  const { from, to } = useMemo(() => resolved(range), [range, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const days = Math.max(1, Math.ceil((+to - +from) / 864e5));
  // variables: options from the data, chained (a variable may use earlier ones)
  const varKey = JSON.stringify([d?.variables, range]);
  useEffect(() => {
    if (!d?.variables?.length) return;
    let dead = false;
    (async () => {
      const opts: Record<string, string[]> = {}, vals: VarValues = { ...varVals };
      for (const v of d.variables ?? []) {
        let o: string[] = [];
        if (v.type === "query" && v.query) o = await api.get<string[]>(`/api/logs/variable?query=${encodeURIComponent(interpolate(v.query, vals))}&from=${from.toISOString()}&to=${to.toISOString()}`).catch(() => []) ?? [];
        else if (v.type === "custom" || v.type === "interval") o = v.options ?? [];
        else if (v.type === "constant") o = v.options?.slice(0, 1) ?? [];
        opts[v.name] = o;
        if (!vals[v.name]?.length || (v.type !== "textbox" && !vals[v.name].every((x) => x === "$__all" || o.includes(x))))
          vals[v.name] = v.default?.length ? v.default : v.includeAll ? ["$__all"] : o.slice(0, 1);
      }
      if (!dead) { setVarOpts(opts); setVarVals(vals); }
    })();
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [varKey]);
  // annotations: lines matching each annotation query become markers
  const annKey = JSON.stringify([d?.annotations, range, varVals, tick]);
  useEffect(() => {
    const anns = (d?.annotations ?? []).filter((a) => !a.hidden && a.query);
    if (!anns.length) { setMarks([]); return; }
    Promise.all(anns.map((a) => api.post<LogResult>("/api/logs/query", { query: interpolate(a.query, varVals), from, to, limit: 100 })
      .then((x) => (x.rows ?? []).map((row) => { const j = jsonLine(row.line); const txt = a.text ? (row.labels[a.text] ?? String(j?.[a.text] ?? "")) : String(j?.msg ?? row.line); return { t: +new Date(row.at), text: `${a.name}: ${txt}`, color: a.color }; })).catch(() => [] as Mark[])))
      .then((all) => setMarks(all.flat()));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [annKey]);
  useEffect(() => { if (edit) api.get<LabelInfo[]>(`/api/logs/labels?from=${from.toISOString()}&to=${to.toISOString()}`).then((x) => setLabels(x ?? [])).catch(() => {}); }, [edit, range]); // eslint-disable-line react-hooks/exhaustive-deps
  // drag and resize on the 24-column grid
  useEffect(() => {
    if (!drag || !d) return;
    const cell = () => { const g = grid.current!.getBoundingClientRect(); return { cw: (g.width + 8) / 24, rh: ROW_H + 8 }; };
    const mv = (ev: PointerEvent) => {
      const { cw, rh } = cell();
      const dx = Math.round((ev.clientX - drag.x0) / cw), dy = Math.round((ev.clientY - drag.y0) / rh);
      const p = drag.mode === "move" ? { ...drag.pos, x: clamp(drag.pos.x + dx, 0, 24 - drag.pos.w), y: Math.max(0, drag.pos.y + dy) }
        : { ...drag.pos, w: clamp(drag.pos.w + dx, 2, 24 - drag.pos.x), h: Math.max(2, drag.pos.h + dy) };
      setD((cur) => cur && { ...cur, widgets: cur.widgets.map((w, j) => (j === drag.i ? { ...w, pos: p } : w)) });
    };
    const up = () => { setD((cur) => cur && { ...cur, widgets: compact(cur.widgets, drag.i) }); setDrag(null); setDirty(true); };
    window.addEventListener("pointermove", mv); window.addEventListener("pointerup", up);
    return () => { window.removeEventListener("pointermove", mv); window.removeEventListener("pointerup", up); };
  }, [drag]); // eslint-disable-line react-hooks/exhaustive-deps

  const canEdit = !!d && !!s && (d.owner === s.id || (s.roles ?? []).includes("cm:admin")) && (acc?.areas.dashboards === "work" || acc?.areas.dashboards === "manage");
  const roles = useMemo(() => Array.from(new Set([...(roleNames ?? []), ...(queues ?? []).flatMap((q) => q.roles ?? [])].filter((x) => x && !x.startsWith("queue:")))).sort(), [roleNames, queues]);
  if (!d) return <div className="page"><Err e={error} /></div>;
  const upd = (p: Partial<Dash>) => { setD({ ...d, ...p }); setDirty(true); setMsg(undefined); };
  const updW = (i: number, p: Partial<Widget>) => upd({ widgets: d.widgets.map((w, j) => (j === i ? { ...w, ...p } : w)) });
  const bottom = () => d.widgets.reduce((m, w) => Math.max(m, (w.pos?.y ?? 0) + (w.pos?.h ?? 0)), 0);
  const add = (type: string) => {
    const base = WIDGET_TYPES.find((x) => x.value === type)!;
    const w: Widget = { type, title: t(base.label), w: type === "chart" ? 8 : 6,
      ...(type === "chart" ? { groupBy: "created.week", chart: "bars", measures: [{ label: "Cases", agg: "count" }] } : {}),
      ...(type === "figures" ? { measures: [{ label: "Cases", agg: "count" }] } : {}),
      ...(type === "pivot" ? { groupBy: "stage", splitBy: "processKey", measures: [{ label: "Cases", agg: "count" }] } : {}),
      ...(type === "work" || type === "cases" ? { limit: 10 } : {}), ...(type === "text" ? { text: "" } : {}),
      ...(type === "query" ? { viz: "timeseries", queries: [{ ref: "A", expr: "" }], title: "New panel" } : {}),
      ...(type === "row" ? { row: true, title: "Row" } : {}) };
    w.pos = { x: 0, y: bottom(), w: type === "row" ? 24 : 12, h: type === "row" ? 1 : 8 };
    if (type === "row") w.type = "text";
    const next = [...d.widgets, w];
    upd({ widgets: next }); setSel(next.length - 1);
    if (type === "query") setPanelEdit(next.length - 1);
  };
  const save = () => api.put<Dash>(`/api/dashboards/${d.id}`, { ...d, from: range.from, to: range.to, days, process: proc || undefined, refresh: refresh || undefined })
    .then((x) => { setD({ ...x, widgets: layout(x.widgets) }); setDirty(false); setMsg(t("Saved")); setTick((k) => k + 1); }).catch((x) => setE(x.message));
  const remove = async () => {
    if (await dlg.confirm(`${t("Delete dashboard")}: ${d.name}`, { ok: t("Delete"), danger: true })) api.del(`/api/dashboards/${d.id}`).then(() => r.push("/dashboards")).catch((x) => setE(x.message));
  };
  const cur = d.widgets[sel];
  const filter = { days, process: proc || undefined, where: d.where };
  const zoom = (f: number, tt: number) => setRange({ from: new Date(f).toISOString(), to: new Date(tt).toISOString() });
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
  const varNames = (d.variables ?? []).map((v) => v.name);

  if (panelEdit >= 0 && d.widgets[panelEdit]?.type === "query") {
    return (
      <div className="db db-pe">
        <PanelEditor p={d.widgets[panelEdit] as QueryPanel} onChange={(p) => updW(panelEdit, p as Partial<Widget>)} onClose={() => setPanelEdit(-1)}
          range={range} vars={varVals} varNames={varNames} labels={labels}>
          <div className="pe-tp"><TimePicker value={range} onChange={setRange} /></div>
        </PanelEditor>
      </div>
    );
  }

  const download = (format: string, panel?: string) => {
    if (!d.id) return;
    const q = new URLSearchParams({ format, from: range.from, to: range.to });
    if (proc) q.set("process", proc);
    if (panel) q.set("panel", panel);
    Object.entries(varVals).forEach(([k, v]) => q.set(`var-${k}`, v.includes("$__all") ? ".*" : v.join("|")));
    setMsg(t("Preparing…"));
    api.download(`/api/dashboards/${d.id}/export?${q}`).then(() => setMsg(undefined)).catch((x) => { setMsg(undefined); setE(x.message); });
  };

  // rows hide the panels under them when collapsed; repeat copies a panel per variable value
  let hiddenBy = "";
  const items: { w: Widget; i: number; vars: VarValues; key: string; pos: Pos }[] = [];
  d.widgets.forEach((w, i) => {
    const pos = w.pos ?? { x: 0, y: 0, w: 12, h: 8 };
    if (w.row) { hiddenBy = collapsed[w.id ?? String(i)] ? w.id ?? String(i) : ""; items.push({ w, i, vars: varVals, key: w.id ?? String(i), pos }); return; }
    if (hiddenBy && !edit) return;
    const rv = w.repeat ? (varVals[w.repeat]?.includes("$__all") ? varOpts[w.repeat] ?? [] : varVals[w.repeat] ?? []) : [];
    if (w.repeat && rv.length > 1 && !edit) {
      const per = Math.max(2, Math.floor(24 / Math.min(rv.length, Math.floor(24 / Math.max(2, pos.w)))));
      rv.forEach((v, k) => items.push({ w, i, vars: { ...varVals, [w.repeat!]: [v] }, key: `${w.id ?? i}-${v}`, pos: { ...pos, w: per, x: (k * per) % 24, y: pos.y + Math.floor((k * per) / 24) * pos.h } }));
    } else items.push({ w, i, vars: varVals, key: w.id ?? String(i), pos });
  });

  return (
    <div className={"db" + (edit ? " db-edit" : "")}>
      {dlg.node}
      <div className="db-head">
        <div className="db-titles">
          <span className="small"><Link href="/dashboards">{t("Dashboards")}</Link>{d.folder ? ` / ${d.folder}` : ""}<span className="muted"> · {d.roles?.length ? `${t("Shared with")} ${d.roles.map((x) => (x === "*" ? t("everyone") : x)).join(", ")}` : t("Only you")}</span></span>
          {edit ? <input className="fb-name" value={d.name} onChange={(x) => upd({ name: x.target.value })} aria-label={t("Dashboard name")} /> : <h1>{d.name}</h1>}
        </div>
        <span className="fb-sp" />
        {msg && <span className="small th-ok">{msg}</span>}
        <TimePicker value={range} onChange={(x) => { setRange(x); if (edit) setDirty(true); }} refresh={refresh} onRefresh={(x) => { setRefresh(x); if (edit) setDirty(true); }} onRun={() => setTick((k) => k + 1)} />
        {canEdit && <div className="fb-seg"><button className={!edit ? "on" : ""} onClick={() => { setEdit(false); setSel(-1); setSettings(false); }}>{t("View")}</button><button className={edit ? "on" : ""} onClick={() => setEdit(true)}>{t("Edit")}</button></div>}
        {edit ? <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button> : <>
          <button className="btn-s" onClick={() => window.print()}>{t("Print")}</button>
          <Dropdown placeholder={t("Export")} value="" onChange={(v: string) => { if (v === "json") exportDash(d); else download(v); }}
            options={[{ value: "pdf", label: t("PDF") }, { value: "xlsx", label: t("Excel (all tables)") }, { value: "json", label: t("Dashboard definition (JSON)") }]} />
        </>}
      </div>
      <Err e={error ?? e} />
      <div className="db-filters">
        {(d.variables ?? []).filter((v) => !v.hidden && v.type !== "constant").map((v) => (
          <label key={v.name} className="db-var"><span>{v.label || v.name}</span>
            {v.type === "textbox" ? <input value={varVals[v.name]?.[0] ?? ""} onChange={(x) => setVarVals({ ...varVals, [v.name]: [x.target.value] })} />
              : v.type === "adhoc" ? <AdhocFilter value={varVals[v.name] ?? []} labels={labels} onChange={(x) => setVarVals({ ...varVals, [v.name]: x })} />
              : <Dropdown multiple={v.multi} options={[...(v.includeAll ? [{ value: "$__all", label: t("All") }] : []), ...(varOpts[v.name] ?? []).map((o) => ({ value: o, label: o }))]}
                value={v.multi ? varVals[v.name] ?? [] : varVals[v.name]?.[0] ?? ""} onChange={(x: string | string[]) => {
                  let arr = Array.isArray(x) ? x : [x];
                  if (arr.length > 1 && arr[arr.length - 1] === "$__all") arr = ["$__all"]; else if (arr.length > 1) arr = arr.filter((y) => y !== "$__all");
                  setVarVals({ ...varVals, [v.name]: arr });
                }} />}
          </label>
        ))}
        {d.widgets.some((w) => w.type !== "query" && w.type !== "text") && <Dropdown placeholder={t("All case types")} options={[{ value: "", label: t("All case types") }, ...(procs ?? []).map((p) => ({ value: p.key, label: p.name }))]} value={proc} onChange={(v) => { setProc(v); if (edit) setDirty(true); }} />}
        {(d.where ?? []).map((w, i) => <span key={i} className="wq-chip">{caseFieldOpts.find((o) => o.value === w.field)?.label ?? w.field} {OPS.find((o) => o.value === w.op)?.label} {w.value}{edit && <button aria-label={t("Remove")} onClick={() => upd({ where: (d.where ?? []).filter((_, j) => j !== i) })}>×</button>}</span>)}
        {edit && <AddRule fields={caseFieldOpts} onAdd={(x) => upd({ where: [...(d.where ?? []), x] })} label={t("Case filter")} />}
        {(d.annotations ?? []).length > 0 && <span className="db-ann">{(d.annotations ?? []).map((a, i) => <button key={i} className={"ob-ck" + (a.hidden ? "" : " on")} onClick={() => upd({ annotations: (d.annotations ?? []).map((x, j) => (j === i ? { ...x, hidden: !x.hidden } : x)) })}>{a.name}</button>)}</span>}
      </div>
      <div className="db-body">
        <div className="db-grid" ref={grid} style={{ gridAutoRows: ROW_H }}>
          {items.map(({ w, i, vars, key, pos }) => w.row ? (
            <div key={key} className={"db-row" + (sel === i ? " sel" : "")} style={{ gridColumn: "1 / -1", gridRow: `${pos.y + 1} / span 1` }} onClick={() => edit && setSel(i)}>
              <button className="db-rowt" onClick={() => setCollapsed({ ...collapsed, [key]: !collapsed[key] })}>{collapsed[key] ? "▸" : "▾"} {interpolateText(w.title, vars)}</button>
              {edit && <span className="db-handle" onPointerDown={(ev) => { ev.preventDefault(); setDrag({ i, mode: "move", x0: ev.clientX, y0: ev.clientY, pos }); }}>⠿</span>}
            </div>
          ) : (
            <section key={key} className={"db-w" + (sel === i ? " sel" : "")} style={{ gridColumn: `${pos.x + 1} / span ${pos.w}`, gridRow: `${pos.y + 1} / span ${pos.h}` }} onClick={() => edit && setSel(i)}>
              <h4 className={edit ? "db-drag" : ""} onPointerDown={(ev) => { if (!edit || (ev.target as HTMLElement).closest("button")) return; ev.preventDefault(); setDrag({ i, mode: "move", x0: ev.clientX, y0: ev.clientY, pos: w.pos ?? pos }); }}>
                <span>{interpolateText(w.title, vars)}</span>
                {w.type === "query" && <PanelLinks p={w as QueryPanel} vars={vars} />}
                {edit && w.type === "query" && <button className="btn-s db-pedit" onClick={() => setPanelEdit(i)}>{t("Edit")}</button>}
                {!edit && w.type !== "text" && <button className="btn-s db-pedit db-noprint" title={t("Download as Excel")} onClick={() => download("xlsx", w.id)}>{t("Excel")}</button>}
                {!edit && w.type === "query" && <button className="btn-s db-pedit" title={t("Open in Explore")} onClick={() => { const q = (w.queries ?? [])[0]; if (q) r.push(`/explore?q=${encodeURIComponent(interpolate(q.expr, vars))}&from=${encodeURIComponent(range.from)}&to=${encodeURIComponent(range.to)}`); }}>{t("Explore")}</button>}
              </h4>
              <div className="db-wbody">
                {w.type === "query" ? <PanelView p={w as QueryPanel} range={range} vars={vars} marks={marks} tick={tick} onZoom={zoom} /> : <WidgetView w={w} filter={filter} tick={tick} />}
              </div>
              {edit && <span className="db-rs" onPointerDown={(ev) => { ev.preventDefault(); ev.stopPropagation(); setDrag({ i, mode: "size", x0: ev.clientX, y0: ev.clientY, pos: w.pos ?? pos }); }} />}
            </section>
          ))}
          {!d.widgets.length && <div className="wq-empty" style={{ gridColumn: "1 / -1" }}>{edit ? t("Add a panel from the side.") : t("This dashboard has no panels yet.")}</div>}
        </div>
        {edit && (
          <aside className="db-side">
            <div className="fb-seg db-sidetabs"><button className={!settings ? "on" : ""} onClick={() => setSettings(false)}>{t("Panels")}</button><button className={settings ? "on" : ""} onClick={() => { setSettings(true); setSel(-1); }}>{t("Settings")}</button></div>
            {settings ? <><DashSettings d={d} upd={upd} roles={roles} onDelete={remove} /><button className="btn-s" onClick={() => exportDash(d)}>{t("Export as JSON")}</button></> : <>
            <h3>{t("Add")}</h3>
            <div className="fb-pal">
              <button onClick={() => add("query")}>{t("Event panel")}</button>
              <button onClick={() => add("row")}>{t("Row")}</button>
              {WIDGET_TYPES.map((x) => <button key={x.value} onClick={() => add(x.value)}>{t(x.label)}</button>)}
            </div>
            {cur ? (
              <div className="db-props">
                <div className="fb-selbar"><b>{cur.title || "—"}</b><span className="fb-sp" />
                  <button className="btn-s" onClick={() => { const c = { ...JSON.parse(JSON.stringify(cur)), id: undefined, pos: { ...(cur.pos ?? { x: 0, y: 0, w: 12, h: 8 }), y: bottom() } }; upd({ widgets: [...d.widgets, c] }); }}>{t("Duplicate")}</button>
                  <button className="btn-s danger" onClick={() => { upd({ widgets: compact(d.widgets.filter((_, j) => j !== sel)) }); setSel(-1); }}>{t("Remove")}</button></div>
                <label className="fb-prop"><span>{t("Title")}</span><input value={cur.title} onChange={(x) => updW(sel, { title: x.target.value })} /></label>
                {cur.type === "query" && <button className="btn" onClick={() => setPanelEdit(sel)}>{t("Edit queries and visualisation")}</button>}
                
                {cur.type === "text" && !cur.row && <label className="fb-prop"><span>{t("Text")}</span><textarea rows={5} value={cur.text ?? ""} onChange={(x) => updW(sel, { text: x.target.value })} /></label>}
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
                {!["text", "query"].includes(cur.type) && <div className="fb-prop"><span>{t("Only where")}</span>
                  {(cur.where ?? []).map((w, wi) => <span key={wi} className="wq-chip">{(isWork(cur) ? workFieldOpts : caseFieldOpts).find((o) => o.value === w.field)?.label ?? w.field} {OPS.find((o) => o.value === w.op)?.label} {w.value}<button aria-label={t("Remove")} onClick={() => updW(sel, { where: (cur.where ?? []).filter((_, j) => j !== wi) })}>×</button></span>)}
                  <AddRule fields={isWork(cur) ? workFieldOpts : caseFieldOpts} onAdd={(x) => updW(sel, { where: [...(cur.where ?? []), x] })} label={t("Condition")} />
                </div>}
              </div>
            ) : null}
            </>}
          </aside>
        )}
      </div>
    </div>
  );
}

const ROW_H = 36;
const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));
const overlap = (a: Pos, b: Pos) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

/** Gives older widgets (width in twelfths) a place on the 24-column grid. */
function layout(ws: Widget[]): Widget[] {
  let x = 0, y = 0, rowH = 0;
  const out = ws.map((w) => {
    if (w.pos) return w;
    const width = Math.min(24, (w.w || 6) * 2), h = w.type === "sla" ? 4 : w.type === "text" ? 4 : 8;
    if (x + width > 24) { x = 0; y += rowH; rowH = 0; }
    const pos = { x, y, w: width, h };
    x += width; rowH = Math.max(rowH, h);
    return { ...w, pos };
  });
  return compact(out);
}

/** Moves panels up into free space and pushes overlapping ones down. */
function compact(ws: Widget[], moved = -1): Widget[] {
  const order = ws.map((w, i) => i).sort((a, b) => {
    if (a === moved) return -1; if (b === moved) return 1;
    const pa = ws[a].pos!, pb = ws[b].pos!; return pa.y - pb.y || pa.x - pb.x;
  });
  const placed: Pos[] = [];
  const res = ws.slice();
  for (const i of order) {
    const p = { ...(ws[i].pos ?? { x: 0, y: 0, w: 12, h: 8 }) };
    if (i !== moved) while (p.y > 0 && !placed.some((q) => overlap({ ...p, y: p.y - 1 }, q))) p.y--;
    while (placed.some((q) => overlap(p, q))) p.y++;
    placed.push(p);
    res[i] = { ...ws[i], pos: p };
  }
  return res;
}

function exportDash(d: Dash) {
  const a = document.createElement("a");
  const { id, owner, updatedAt, ...rest } = d; // eslint-disable-line @typescript-eslint/no-unused-vars
  a.href = URL.createObjectURL(new Blob([JSON.stringify(rest, null, 2)], { type: "application/json" }));
  a.download = `${d.name.replace(/[^\w-]+/g, "-").toLowerCase()}.json`; a.click();
}

function AdhocFilter({ value, labels, onChange }: { value: string[]; labels: LabelInfo[]; onChange: (v: string[]) => void }) {
  const [k, setK] = useState("");
  return (
    <span className="db-adhoc">
      {value.map((f) => <span key={f} className="wq-chip">{f}<button onClick={() => onChange(value.filter((x) => x !== f))}>×</button></span>)}
      <Dropdown options={labels.map((l) => ({ value: l.name, label: l.name }))} value={k} onChange={setK} placeholder="label" allowCustom />
      {k && <Dropdown options={Object.keys(labels.find((l) => l.name === k)?.values ?? {}).map((v) => ({ value: v, label: v }))} value="" allowCustom placeholder="value" onChange={(v) => { onChange([...value, `${k}="${v}"`]); setK(""); }} />}
    </span>
  );
}

function DashSettings({ d, upd, roles, onDelete }: { d: Dash; upd: (p: Partial<Dash>) => void; roles: string[]; onDelete: () => void }) {
  const vars = d.variables ?? [];
  const setV = (i: number, p: Partial<DashVar>) => upd({ variables: vars.map((v, j) => (j === i ? { ...v, ...p } : v)) });
  const anns = d.annotations ?? [];
  const setA = (i: number, p: Partial<Annotation>) => upd({ annotations: anns.map((a, j) => (j === i ? { ...a, ...p } : a)) });
  return (
    <div className="db-props">
      <label className="fb-prop"><span>{t("Folder")}</span><input value={d.folder ?? ""} onChange={(x) => upd({ folder: x.target.value || undefined })} /></label>
      <label className="fb-prop"><span>{t("Share with roles")}</span><Dropdown multiple allowCustom options={[{ value: "*", label: t("Everyone") }, ...roles.filter((x) => x !== "*" && !x.startsWith("cm:")).map((x) => ({ value: x, label: x }))]} value={d.roles ?? []} onChange={(v: any) => upd({ roles: v })} /></label>
      <h3>{t("Variables")}</h3>
      {vars.map((v, i) => (
        <div key={i} className="db-vared">
          <div className="pe-row"><input value={v.name} placeholder="name" onChange={(x) => setV(i, { name: x.target.value.replace(/\W/g, "") })} /><input value={v.label ?? ""} placeholder={t("Label")} onChange={(x) => setV(i, { label: x.target.value })} /><button className="fb-x" onClick={() => upd({ variables: vars.filter((_, j) => j !== i) })}>×</button></div>
          <Dropdown options={[{ value: "query", label: t("Values from the data") }, { value: "custom", label: t("Fixed list") }, { value: "interval", label: t("Interval") }, { value: "textbox", label: t("Free text") }, { value: "constant", label: t("Constant") }, { value: "adhoc", label: t("Ad hoc filters") }]} value={v.type} onChange={(x) => setV(i, { type: x })} />
          {v.type === "query" && <input className="mono" value={v.query ?? ""} placeholder='label_values({case_type=~".+"}, step)' onChange={(x) => setV(i, { query: x.target.value })} />}
          {(v.type === "custom" || v.type === "interval" || v.type === "constant") && <input value={(v.options ?? []).join(", ")} placeholder={v.type === "interval" ? "1m, 5m, 1h" : "a, b, c"} onChange={(x) => setV(i, { options: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} />}
          {v.type !== "textbox" && v.type !== "constant" && v.type !== "adhoc" && <div className="pe-row"><button className={"ob-ck" + (v.multi ? " on" : "")} onClick={() => setV(i, { multi: !v.multi })}>{t("Several values")}</button><button className={"ob-ck" + (v.includeAll ? " on" : "")} onClick={() => setV(i, { includeAll: !v.includeAll })}>{t("Include All")}</button><button className={"ob-ck" + (v.hidden ? " on" : "")} onClick={() => setV(i, { hidden: !v.hidden })}>{t("Hide")}</button></div>}
        </div>
      ))}
      <button className="link small" onClick={() => upd({ variables: [...vars, { name: "var" + (vars.length + 1), type: "query", query: "label_values(case_type)" }] })}>+ {t("Variable")}</button>
      <h3>{t("Annotations")}</h3>
      {anns.map((a, i) => (
        <div key={i} className="db-vared">
          <div className="pe-row"><input value={a.name} placeholder={t("Name")} onChange={(x) => setA(i, { name: x.target.value })} /><input value={a.text ?? ""} placeholder={t("Text field (default msg)")} onChange={(x) => setA(i, { text: x.target.value || undefined })} /><button className="fb-x" onClick={() => upd({ annotations: anns.filter((_, j) => j !== i) })}>×</button></div>
          <input className="mono" value={a.query} placeholder='{event="incident.raised"}' onChange={(x) => setA(i, { query: x.target.value })} />
        </div>
      ))}
      <button className="link small" onClick={() => upd({ annotations: [...anns, { name: t("Incidents"), query: '{level="error"}' }] })}>+ {t("Annotation")}</button>
      <ReportSettings d={d} upd={upd} />
      <button className="btn-s danger mt" onClick={onDelete}>{t("Delete dashboard")}</button>
    </div>
  );
}

const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
function ReportSettings({ d, upd }: { d: Dash; upd: (p: Partial<Dash>) => void }) {
  const r: Report = d.report ?? { enabled: false, every: "weekly", at: "08:00", weekday: 1, emails: [] };
  const set = (p: Partial<Report>) => upd({ report: { ...r, ...p } });
  const [msg, setMsg] = useState<string>();
  return (
    <>
      <h3>{t("Scheduled report")}</h3>
      <button type="button" className="fb-toggle" onClick={() => set({ enabled: !r.enabled })}><span>{t("E-mail a summary of this dashboard")}</span><i className={r.enabled ? "on" : ""} /></button>
      {r.enabled && <div className="db-vared">
        <div className="pe-row">
          <Dropdown options={[{ value: "daily", label: t("Every day") }, { value: "weekly", label: t("Every week") }, { value: "monthly", label: t("Every month") }]} value={r.every} onChange={(v) => set({ every: v })} />
          {r.every === "weekly" && <Dropdown options={DAYS.map((x, i) => ({ value: String(i), label: t(x) }))} value={String(r.weekday ?? 1)} onChange={(v) => set({ weekday: Number(v) })} />}
          {r.every === "monthly" && <Dropdown options={Array.from({ length: 28 }, (_, i) => ({ value: String(i + 1), label: `${t("Day")} ${i + 1}` }))} value={String(r.day ?? 1)} onChange={(v) => set({ day: Number(v) })} />}
          <Dropdown allowCustom options={["06:00", "07:00", "08:00", "09:00", "12:00", "17:00", "18:00"].map((x) => ({ value: x, label: x }))} value={r.at ?? "08:00"} onChange={(v) => set({ at: v })} />
        </div>
        <input value={r.emails.join(", ")} placeholder="name@example.com, team@example.com" onChange={(x) => set({ emails: x.target.value.split(",").map((y) => y.trim()).filter(Boolean) })} aria-label={t("Send to")} />
        <Dropdown multiple placeholder={t("No attachments")} options={[{ value: "pdf", label: t("Attach PDF") }, { value: "xlsx", label: t("Attach Excel") }]} value={r.formats ?? []} onChange={(v: string[]) => set({ formats: v.length ? v : undefined })} />
        <input value={r.subject ?? ""} placeholder={`${t("Dashboard report")}: ${d.name}`} onChange={(x) => set({ subject: x.target.value || undefined })} aria-label={t("Subject")} />
        <div className="pe-row">{r.lastSent && <span className="small muted">{t("Last sent")} {new Date(r.lastSent).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}</span>}<span className="fb-sp" />
          <button className="btn-s" disabled={!d.id || !r.emails.length} onClick={() => api.post(`/api/dashboards/${d.id}/report`).then(() => setMsg(t("Queued"))).catch((x) => setMsg(x.message))}>{t("Send now")}</button></div>
        {msg && <span className="small">{msg}</span>}
      </div>}
    </>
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
  if (!res.rows?.length) return <div className="small muted">{t("No data for this period")}</div>;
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
