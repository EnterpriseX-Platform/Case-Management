"use client";
// Event-log dashboard panel: runs its queries (with dashboard variables),
// applies transformations and draws the chosen visualisation. The editor
// sets queries, visualisation, options, thresholds, mappings, overrides,
// transformations, links and repeat.
import { useEffect, useMemo, useState } from "react";
import Link from "@/components/TLink";
import { api } from "@/lib/api";
import { fillLink, interpolate, interpolateText, LabelInfo, LogResult, Row, Series, seriesName, UNITS, VarValues, resolved, TimeRange } from "@/lib/logql";
import Dropdown from "@/components/Dropdown";
import QueryEditor from "./QueryEditor";
import LogsView, { LogOpts } from "./logs";
import { BarGauge, colorize, Gauge, Heatmap, Histogram, Mark, Named, Pie, reduceSeries, SeriesTable, Stat, TimeChart, VizOptions } from "./viz";

export type PanelQuery = { ref: string; expr: string; legend?: string; hide?: boolean; source?: string };
export type Transform = { type: string; [k: string]: any };
export type PanelLink = { title: string; url: string };
export type QueryPanel = {
  id?: string; type: "query"; title: string; w: number; viz?: string; queries?: PanelQuery[]; options?: VizOptions & LogOpts & Record<string, any>;
  transform?: Transform[]; links?: PanelLink[]; repeat?: string; pos?: { x: number; y: number; w: number; h: number }; text?: string;
};

export const VIZ = [
  { value: "timeseries", label: "Time series" }, { value: "bar", label: "Bar chart" }, { value: "stat", label: "Stat" }, { value: "gauge", label: "Gauge" },
  { value: "bargauge", label: "Bar gauge" }, { value: "table", label: "Table" }, { value: "logs", label: "Logs" }, { value: "pie", label: "Pie chart" },
  { value: "heatmap", label: "Heat map" }, { value: "histogram", label: "Histogram" }, { value: "text", label: "Text" },
];
const TRANSFORMS = [
  { value: "filter", label: "Filter series by name" }, { value: "rename", label: "Rename series" }, { value: "group", label: "Group by label" },
  { value: "calc", label: "Add field from calculation" }, { value: "sort", label: "Sort" }, { value: "limit", label: "Limit" },
];

export function applyTransforms(series: Named[], ts: Transform[] = []): Named[] {
  let out = series;
  for (const t of ts) {
    switch (t.type) {
      case "filter": { let re: RegExp | null = null; try { re = new RegExp(t.match ?? ""); } catch { /* invalid pattern */ }
        out = re ? out.filter((s) => (t.exclude ? !re!.test(s.name) : re!.test(s.name))) : out; break; }
      case "rename": out = out.map((s) => (s.name === t.from ? { ...s, name: t.to ?? s.name } : s)); break;
      case "sort": out = [...out].sort((a, b) => (t.by === "name" ? a.name.localeCompare(b.name) : reduceSeries(a) - reduceSeries(b)) * (t.desc ? -1 : 1)); break;
      case "limit": out = out.slice(0, Number(t.n) || 10); break;
      case "group": {
        const g = new Map<string, Named>();
        for (const s of out) {
          const k = s.labels[t.by] ?? "(none)";
          const cur = g.get(k) ?? { labels: { [t.by]: k }, points: [], name: k, color: s.color };
          const m = new Map(cur.points.map((p) => [p.t, p.v]));
          for (const p of s.points) m.set(p.t, t.fn === "max" ? Math.max(m.get(p.t) ?? -Infinity, p.v) : t.fn === "min" ? Math.min(m.get(p.t) ?? Infinity, p.v) : (m.get(p.t) ?? 0) + p.v);
          g.set(k, { ...cur, points: Array.from(m, ([tt, v]) => ({ t: tt, v })).sort((a, b) => a.t - b.t) });
        }
        out = Array.from(g.values()); break;
      }
      case "calc": {
        const a = out.find((s) => s.name === t.a), b = out.find((s) => s.name === t.b);
        if (!a || (!b && t.b !== "" && isNaN(Number(t.b)))) break;
        const bv = b ? new Map(b.points.map((p) => [p.t, p.v])) : null;
        const pts = a.points.flatMap((p) => {
          const y = bv ? bv.get(p.t) : Number(t.b);
          if (y == null) return [];
          const v = t.op === "-" ? p.v - y : t.op === "*" ? p.v * y : t.op === "/" ? (y ? p.v / y : NaN) : p.v + y;
          return isNaN(v) ? [] : [{ t: p.t, v }];
        });
        const s: Named = { labels: {}, points: pts, name: t.name || "calc", color: "var(--series-5)" };
        out = t.replace ? [s] : [...out, s]; break;
      }
    }
  }
  return out;
}

export function PanelView({ p, range, vars, marks = [], tick, onZoom, onTitle }: {
  p: QueryPanel; range: TimeRange; vars: VarValues; marks?: Mark[]; tick: number; onZoom?: (f: number, t: number) => void; onTitle?: (t: string) => void;
}) {
  const [res, setRes] = useState<Record<string, LogResult>>({});
  const [err, setErr] = useState<string>();
  const [logOpts, setLogOpts] = useState<LogOpts>({});
  const { from, to } = useMemo(() => resolved(range), [range, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const key = JSON.stringify([p.queries, p.viz, vars, range, tick]);
  useEffect(() => {
    if (p.viz === "text") return;
    let dead = false;
    const qs = (p.queries ?? []).filter((q) => q.expr && !q.hide);
    Promise.all(qs.map((q) => api.post<LogResult>("/api/logs/query", { source: q.source || undefined, query: interpolate(q.expr, vars), from, to, limit: p.viz === "logs" ? 500 : 100 }).then((r) => [q.ref, r] as const)))
      .then((all) => { if (!dead) { setRes(Object.fromEntries(all)); setErr(undefined); } })
      .catch((e) => !dead && setErr(e.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  useEffect(() => { onTitle?.(interpolateText(p.title, vars)); }, [p.title, vars]); // eslint-disable-line react-hooks/exhaustive-deps
  const o = p.options ?? {};
  if (p.viz === "text") return <div className="db-text">{interpolate(p.text ?? o.text ?? "", vars)}</div>;
  if (err) return <div className="small late-t">{err}</div>;
  const qs = (p.queries ?? []).filter((q) => res[q.ref]);
  if (!qs.length) return <div className="db-wait" />;
  if (p.viz === "logs") {
    const rows: Row[] = qs.flatMap((q) => res[q.ref].rows ?? []).sort((a, b) => b.at.localeCompare(a.at));
    return <LogsView rows={rows} opts={{ ...o, ...logOpts }} compact={false} setOpts={o.controls ? setLogOpts : undefined} />;
  }
  const raw: { s: Series; name: string }[] = qs.flatMap((q) => {
    const r = res[q.ref];
    if (r.kind === "logs") return (r.volume ?? []).map((s) => ({ s, name: s.labels.level ?? q.ref }));
    return (r.series ?? []).map((s) => ({ s, name: seriesName(s, q.legend ? interpolateText(q.legend, vars) : undefined, qs.length > 1 ? q.ref : undefined) }));
  });
  const series = applyTransforms(colorize(raw.map((x) => x.s), raw.map((x) => x.name), o), p.transform);
  const step = res[qs[0].ref]?.stepMs ?? 60000;
  if (!series.length) return <div className="small muted">No data in this time range</div>;
  const link = p.links?.[0];
  const pick = link ? (s: Named) => { const v = reduceSeries(s, o.reduce); location.href = fillLink(link.url, { value: v, labels: s.labels }, vars); } : undefined;
  switch (p.viz) {
    case "stat": return <Stat series={series} opts={o} />;
    case "gauge": return <Gauge series={series} opts={o} />;
    case "bargauge": return <BarGauge series={series} opts={o} />;
    case "pie": return <Pie series={series} opts={o} onPick={pick} />;
    case "table": return <SeriesTable series={series} opts={o} mode={o.tableMode === "time" ? "time" : "series"} onPick={pick} />;
    case "heatmap": return <Heatmap series={series} from={+from} to={+to} step={step} opts={o} />;
    case "histogram": return <Histogram series={series} opts={o} />;
    case "bar": return <TimeChart series={series} from={+from} to={+to} step={step} opts={{ ...o, style: "bars" }} marks={marks} onZoom={onZoom} height={chartH(p, series.length)} onPick={pick ? (s) => pick(s) : undefined} />;
  }
  return <TimeChart series={series} from={+from} to={+to} step={step} opts={o} marks={marks} onZoom={onZoom} height={chartH(p, series.length)} onPick={pick ? (s) => pick(s) : undefined} />;
}

const chartH = (p: QueryPanel, n = 1) => {
  const legendRows = n < 2 || p.options?.legend === "hidden" || p.options?.legend === "right" ? 0 : Math.ceil(n / Math.max(1, Math.floor((p.pos?.w ?? 12) / 4)));
  return Math.max(80, (p.pos?.h ?? 8) * 44 - 70 - legendRows * 20);
};

export function PanelEditor({ p, onChange, onClose, range, vars, varNames, labels, children }: {
  p: QueryPanel; onChange: (p: Partial<QueryPanel>) => void; onClose: () => void; range: TimeRange; vars: VarValues; varNames: string[];
  labels: LabelInfo[]; children?: React.ReactNode;
}) {
  const sources = useSources();
  const [extLabels, setExtLabels] = useState<Record<string, LabelInfo[]>>({});
  useEffect(() => {
    const { from, to } = resolved(range);
    for (const q of p.queries ?? []) if (q.source && !extLabels[q.source]) api.get<LabelInfo[]>(`/api/logs/labels?source=${q.source}&from=${from.toISOString()}&to=${to.toISOString()}`).then((x) => setExtLabels((m) => ({ ...m, [q.source!]: x ?? [] }))).catch(() => {});
  }, [p.queries, range]); // eslint-disable-line react-hooks/exhaustive-deps
  const [tick, setTick] = useState(0);
  const [tab, setTab] = useState<"queries" | "transform">("queries");
  const o = p.options ?? {};
  const setO = (x: Partial<VizOptions & Record<string, any>>) => onChange({ options: { ...o, ...x } });
  const qs = p.queries ?? [];
  const setQ = (i: number, x: Partial<PanelQuery>) => onChange({ queries: qs.map((q, j) => (j === i ? { ...q, ...x } : q)) });
  const ts = p.transform ?? [];
  const setT = (i: number, x: Partial<Transform>) => onChange({ transform: ts.map((t, j) => (j === i ? { ...t, ...x } : t)) });
  const isTime = !p.viz || p.viz === "timeseries" || p.viz === "bar";
  return (
    <div className="pe">
      <div className="pe-head"><b>Edit panel</b><input className="pe-title" value={p.title} onChange={(e) => onChange({ title: e.target.value })} aria-label="Panel title" /><span className="fb-sp" />
        <button className="btn-s" onClick={() => setTick(tick + 1)}>Refresh</button><button className="btn" onClick={onClose}>Back to dashboard</button></div>
      <div className="pe-body">
        <div className="pe-main">
          <section className="pe-preview card">{children}<PanelView p={p} range={range} vars={vars} tick={tick} /></section>
          <div className="pe-tabs fb-seg"><button className={tab === "queries" ? "on" : ""} onClick={() => setTab("queries")}>Queries ({qs.length})</button><button className={tab === "transform" ? "on" : ""} onClick={() => setTab("transform")}>Transformations ({ts.length})</button></div>
          {tab === "queries" && <>
            {qs.map((q, i) => (
              <div key={q.ref} className="card pe-q">
                {sources.length > 0 && <div className="pe-src"><SourcePick sources={sources} value={q.source ?? ""} onChange={(v) => setQ(i, { source: v || undefined })} /></div>}
                <QueryEditor refId={q.ref} value={q.expr} sql={sources.find((x) => x.id === q.source)?.kind === "postgres"} labels={q.source ? extLabels[q.source] ?? [] : labels} onChange={(v) => setQ(i, { expr: v })} onRun={() => setTick(tick + 1)} logsAllowed={p.viz === "logs" || p.viz === "timeseries" || !p.viz}
                  legend={q.legend} onLegend={(v) => setQ(i, { legend: v })} hidden={q.hide} onHide={() => setQ(i, { hide: !q.hide })}
                  onRemove={qs.length > 1 ? () => onChange({ queries: qs.filter((_, j) => j !== i) }) : undefined}
                  onDuplicate={() => onChange({ queries: [...qs, { ...q, ref: "ABCDEFGHIJ"[qs.length] ?? "Z" }] })} />
              </div>
            ))}
            <button className="link" onClick={() => onChange({ queries: [...qs, { ref: "ABCDEFGHIJ"[qs.length] ?? "Z", expr: "" }] })}>+ Add query</button>
            {varNames.length > 0 && <div className="small muted">Variables: {varNames.map((v) => "$" + v).join(" ")} · $__auto uses the panel step</div>}
          </>}
          {tab === "transform" && <>
            {ts.map((t, i) => (
              <div key={i} className="card pe-t">
                <div className="pe-th"><b>{TRANSFORMS.find((x) => x.value === t.type)?.label}</b><span className="fb-sp" /><button className="btn-s danger" onClick={() => onChange({ transform: ts.filter((_, j) => j !== i) })}>Remove</button></div>
                {t.type === "filter" && <div className="pe-row"><input placeholder="Name matches (regex)" value={t.match ?? ""} onChange={(e) => setT(i, { match: e.target.value })} /><button className={"ob-ck" + (t.exclude ? " on" : "")} onClick={() => setT(i, { exclude: !t.exclude })}>Exclude matches</button></div>}
                {t.type === "rename" && <div className="pe-row"><input placeholder="Series name" value={t.from ?? ""} onChange={(e) => setT(i, { from: e.target.value })} /><span>→</span><input placeholder="New name" value={t.to ?? ""} onChange={(e) => setT(i, { to: e.target.value })} /></div>}
                {t.type === "group" && <div className="pe-row"><input placeholder="Label" value={t.by ?? ""} onChange={(e) => setT(i, { by: e.target.value })} /><Dropdown options={["sum", "max", "min"].map((x) => ({ value: x, label: x }))} value={t.fn ?? "sum"} onChange={(v) => setT(i, { fn: v })} /></div>}
                {t.type === "calc" && <div className="pe-row"><input placeholder="Result name" value={t.name ?? ""} onChange={(e) => setT(i, { name: e.target.value })} /><input placeholder="Series A" value={t.a ?? ""} onChange={(e) => setT(i, { a: e.target.value })} />
                  <Dropdown options={["+", "-", "*", "/"].map((x) => ({ value: x, label: x }))} value={t.op ?? "/"} onChange={(v) => setT(i, { op: v })} /><input placeholder="Series B or number" value={t.b ?? ""} onChange={(e) => setT(i, { b: e.target.value })} />
                  <button className={"ob-ck" + (t.replace ? " on" : "")} onClick={() => setT(i, { replace: !t.replace })}>Show only result</button></div>}
                {t.type === "sort" && <div className="pe-row"><Dropdown options={[{ value: "value", label: "By value" }, { value: "name", label: "By name" }]} value={t.by ?? "value"} onChange={(v) => setT(i, { by: v })} /><button className={"ob-ck" + (t.desc ? " on" : "")} onClick={() => setT(i, { desc: !t.desc })}>Descending</button></div>}
                {t.type === "limit" && <div className="pe-row"><input inputMode="numeric" value={t.n ?? 10} onChange={(e) => setT(i, { n: Number(e.target.value) })} /></div>}
              </div>
            ))}
            <Dropdown options={TRANSFORMS} value="" placeholder="+ Add transformation" onChange={(v) => onChange({ transform: [...ts, { type: v }] })} />
          </>}
        </div>
        <aside className="pe-side">
          <div className="pe-sec"><h3>Visualisation</h3><div className="pe-viz">{VIZ.map((v) => <button key={v.value} className={(p.viz ?? "timeseries") === v.value ? "on" : ""} onClick={() => onChange({ viz: v.value })}>{v.label}</button>)}</div></div>
          {p.viz === "text" ? <div className="pe-sec"><h3>Text</h3><textarea rows={6} value={p.text ?? ""} onChange={(e) => onChange({ text: e.target.value })} /></div> : <>
            {p.viz !== "logs" && <div className="pe-sec"><h3>Standard options</h3>
              <label className="fb-prop"><span>Unit</span><Dropdown options={UNITS} value={o.unit ?? "short"} onChange={(v) => setO({ unit: v })} /></label>
              <div className="pe-row"><label className="fb-prop"><span>Min</span><input inputMode="decimal" value={o.min ?? ""} onChange={(e) => setO({ min: e.target.value === "" ? undefined : Number(e.target.value) })} /></label>
                <label className="fb-prop"><span>Max</span><input inputMode="decimal" value={o.max ?? ""} onChange={(e) => setO({ max: e.target.value === "" ? undefined : Number(e.target.value) })} /></label>
                <label className="fb-prop"><span>Decimals</span><input inputMode="numeric" value={o.decimals ?? ""} onChange={(e) => setO({ decimals: e.target.value === "" ? undefined : Number(e.target.value) })} /></label></div>
              {!isTime && <label className="fb-prop"><span>Calculation</span><Dropdown options={["last", "max", "min", "avg", "sum"].map((x) => ({ value: x, label: x }))} value={o.reduce ?? "last"} onChange={(v) => setO({ reduce: v as VizOptions["reduce"] })} /></label>}
            </div>}
            {isTime && <div className="pe-sec"><h3>Graph</h3>
              {p.viz !== "bar" && <div className="fb-seg">{(["lines", "area", "points", "bars"] as const).map((s) => <button key={s} className={(o.style ?? "lines") === s ? "on" : ""} onClick={() => setO({ style: s })}>{s}</button>)}</div>}
              <button className={"ob-ck" + (o.stack ? " on" : "")} onClick={() => setO({ stack: !o.stack })}>Stack series</button>
              <label className="fb-prop"><span>Legend</span><Dropdown options={[{ value: "bottom", label: "Bottom" }, { value: "right", label: "Right" }, { value: "hidden", label: "Hidden" }]} value={o.legend ?? "bottom"} onChange={(v) => setO({ legend: v as VizOptions["legend"] })} /></label>
              <button className={"ob-ck" + (o.showThresholds ? " on" : "")} onClick={() => setO({ showThresholds: !o.showThresholds })}>Show thresholds as lines</button>
            </div>}
            {p.viz === "stat" && <div className="pe-sec"><h3>Stat</h3><button className={"ob-ck" + (o.graph !== false ? " on" : "")} onClick={() => setO({ graph: o.graph === false })}>Show sparkline</button></div>}
            {p.viz === "pie" && <div className="pe-sec"><h3>Pie</h3><button className={"ob-ck" + (o.donut !== false ? " on" : "")} onClick={() => setO({ donut: o.donut === false })}>Donut</button></div>}
            {p.viz === "table" && <div className="pe-sec"><h3>Table</h3><div className="fb-seg"><button className={o.tableMode !== "time" ? "on" : ""} onClick={() => setO({ tableMode: "series" })}>One row per series</button><button className={o.tableMode === "time" ? "on" : ""} onClick={() => setO({ tableMode: "time" })}>One row per time</button></div></div>}
            {p.viz === "logs" && <div className="pe-sec"><h3>Logs</h3>
              {(["time", "uniqueLabels", "wrap", "prettify", "controls"] as const).map((k) => <button key={k} className={"ob-ck" + ((k === "time" || k === "wrap" ? o[k] !== false : o[k]) ? " on" : "")} onClick={() => setO({ [k]: !(k === "time" || k === "wrap" ? o[k] !== false : o[k]) })}>{{ time: "Time", uniqueLabels: "Unique labels", wrap: "Wrap lines", prettify: "Prettify JSON", controls: "Viewer controls" }[k]}</button>)}
              <label className="fb-prop"><span>Order</span><Dropdown options={[{ value: "desc", label: "Newest first" }, { value: "asc", label: "Oldest first" }]} value={o.order ?? "desc"} onChange={(v) => setO({ order: v })} /></label>
            </div>}
            {p.viz !== "logs" && <>
              <div className="pe-sec"><h3>Thresholds</h3>
                {(o.thresholds ?? []).map((t, i) => <div key={i} className="pe-row"><Swatches value={toHex(t.color)} onChange={(c) => setO({ thresholds: (o.thresholds ?? []).map((x, j) => (j === i ? { ...x, color: c } : x)) })} />
                  <input inputMode="decimal" value={t.value} onChange={(e) => setO({ thresholds: (o.thresholds ?? []).map((x, j) => (j === i ? { ...x, value: Number(e.target.value) } : x)) })} />
                  <button className="fb-x" onClick={() => setO({ thresholds: (o.thresholds ?? []).filter((_, j) => j !== i) })}>×</button></div>)}
                <button className="link small" onClick={() => setO({ thresholds: [...(o.thresholds ?? []), { value: (o.thresholds ?? []).length ? 80 : 0, color: (o.thresholds ?? []).length ? "#da1e28" : "#24a148" }] })}>+ Threshold</button>
              </div>
              <div className="pe-sec"><h3>Value mappings</h3>
                {(o.mappings ?? []).map((m, i) => <div key={i} className="pe-row"><input placeholder="Value or 10-20" value={m.value} onChange={(e) => setO({ mappings: (o.mappings ?? []).map((x, j) => (j === i ? { ...x, value: e.target.value } : x)) })} /><span>→</span>
                  <input placeholder="Text" value={m.text} onChange={(e) => setO({ mappings: (o.mappings ?? []).map((x, j) => (j === i ? { ...x, text: e.target.value } : x)) })} />
                  <button className="fb-x" onClick={() => setO({ mappings: (o.mappings ?? []).filter((_, j) => j !== i) })}>×</button></div>)}
                <button className="link small" onClick={() => setO({ mappings: [...(o.mappings ?? []), { value: "0", text: "None" }] })}>+ Mapping</button>
              </div>
              <div className="pe-sec"><h3>Overrides · series colours</h3>
                {Object.entries(o.colors ?? {}).map(([n, c]) => <div key={n} className="pe-row"><span className="small">{n}</span><Swatches value={toHex(c)} onChange={(x) => setO({ colors: { ...(o.colors ?? {}), [n]: x } })} /><button className="fb-x" onClick={() => { const c2 = { ...(o.colors ?? {}) }; delete c2[n]; setO({ colors: c2 }); }}>×</button></div>)}
                <AddColor onAdd={(n) => setO({ colors: { ...(o.colors ?? {}), [n]: "#0f62fe" } })} />
              </div>
            </>}
            <div className="pe-sec"><h3>Links</h3>
              {(p.links ?? []).map((l, i) => <div key={i} className="pe-row"><input placeholder="Title" value={l.title} onChange={(e) => onChange({ links: (p.links ?? []).map((x, j) => (j === i ? { ...x, title: e.target.value } : x)) })} />
                <input placeholder="/ops/cases?type=${__field.labels.case_type}" value={l.url} onChange={(e) => onChange({ links: (p.links ?? []).map((x, j) => (j === i ? { ...x, url: e.target.value } : x)) })} />
                <button className="fb-x" onClick={() => onChange({ links: (p.links ?? []).filter((_, j) => j !== i) })}>×</button></div>)}
              <button className="link small" onClick={() => onChange({ links: [...(p.links ?? []), { title: "Open", url: "" }] })}>+ Link</button>
            </div>
            {varNames.length > 0 && <div className="pe-sec"><h3>Repeat</h3><Dropdown options={[{ value: "", label: "Off" }, ...varNames.map((v) => ({ value: v, label: "For each $" + v }))]} value={p.repeat ?? ""} onChange={(v) => onChange({ repeat: v || undefined })} /></div>}
          </>}
        </aside>
      </div>
    </div>
  );
}

const SWATCHES = ["#24a148", "#f1c21b", "#ff832b", "#da1e28", "#0f62fe", "#1192e8", "#6929c4", "#005d5d", "#9f1853", "#8d8d8d"];
function Swatches({ value, onChange }: { value: string; onChange: (c: string) => void }) {
  return <span className="pe-sw">{SWATCHES.map((c) => <button key={c} aria-label={c} className={value === c ? "on" : ""} style={{ background: c }} onClick={() => onChange(c)} />)}</span>;
}

export type Source = { id: string; name: string; kind: string };
export function useSources() {
  const [s, setS] = useState<Source[]>([]);
  useEffect(() => { api.get<Source[]>("/api/logs/sources").then((x) => setS(x ?? [])).catch(() => {}); }, []);
  return s;
}
export function SourcePick({ sources, value, onChange }: { sources: Source[]; value: string; onChange: (v: string) => void }) {
  return <Dropdown options={[{ value: "_events", label: "Case events", hint: "built in" }, ...sources.map((x) => ({ value: x.id, label: x.name, hint: x.kind }))]} value={value || "_events"} onChange={(v: string) => onChange(v === "_events" ? "" : v)} />;
}

function AddColor({ onAdd }: { onAdd: (n: string) => void }) {
  const [n, setN] = useState("");
  return <div className="pe-row"><input placeholder="Series name" value={n} onChange={(e) => setN(e.target.value)} /><button className="btn-s" disabled={!n} onClick={() => { onAdd(n); setN(""); }}>Add</button></div>;
}

function toHex(c: string) {
  if (c.startsWith("#")) return c.length === 7 ? c : "#0f62fe";
  const m: Record<string, string> = { "var(--status-good)": "#24a148", "var(--status-warn)": "#f1c21b", "var(--status-bad)": "#da1e28" };
  return m[c] ?? "#0f62fe";
}

export function PanelLinks({ p, vars }: { p: QueryPanel; vars: VarValues }) {
  if (!p.links?.length) return null;
  return <span className="db-links">{p.links.map((l, i) => <Link key={i} href={fillLink(l.url, {}, vars)} className="small">{l.title}</Link>)}</span>;
}
