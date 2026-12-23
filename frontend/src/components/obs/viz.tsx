"use client";
// Visualisations for event-log queries: time series (lines, bars, area,
// stacked), stat, gauge, bar gauge, pie, heat map, histogram and table.
// Every chart has a hover read-out; time charts zoom by dragging.
import { locale, t } from "@/lib/i18n";
import { Fragment, useMemo, useRef, useState } from "react";
import { fmtTime, fmtValue, SERIES_COLORS, Series } from "@/lib/logql";

export type Threshold = { value: number; color: string };
export type Mapping = { value: string; text: string; color?: string };
export type VizOptions = {
  unit?: string; decimals?: number; min?: number; max?: number; stack?: boolean; style?: "lines" | "bars" | "area" | "points";
  legend?: "bottom" | "right" | "hidden"; thresholds?: Threshold[]; mappings?: Mapping[]; reduce?: "last" | "max" | "min" | "avg" | "sum";
  colors?: Record<string, string>; graph?: boolean; orientation?: "horizontal" | "vertical"; donut?: boolean; buckets?: number;
  showThresholds?: boolean; fill?: number; lineWidth?: number; text?: string; columns?: string[];
};
/** How a series becomes one value; the words are translated where they are shown. */
export const REDUCE = [{ value: "last", label: "Latest value" }, { value: "max", label: "Maximum" }, { value: "min", label: "Minimum" }, { value: "avg", label: "Average" }, { value: "sum", label: "Sum" }];
export type Named = Series & { name: string; color: string };
export type Mark = { t: number; text: string; color?: string };

export function colorize(series: Series[], names: string[], opts: VizOptions): Named[] {
  return series.map((s, i) => ({ ...s, name: names[i], color: opts.colors?.[names[i]] ?? SERIES_COLORS[i % SERIES_COLORS.length] }));
}

export function reduceSeries(s: Series, how: VizOptions["reduce"] = "last") {
  const v = s.points.map((p) => p.v).filter((x) => !isNaN(x));
  if (!v.length) return NaN;
  switch (how) {
    case "max": return Math.max(...v);
    case "min": return Math.min(...v);
    case "avg": return v.reduce((a, b) => a + b, 0) / v.length;
    case "sum": return v.reduce((a, b) => a + b, 0);
  }
  return v[v.length - 1];
}

export function thresholdColor(v: number, th?: Threshold[]) {
  if (!th?.length) return undefined;
  let c = th[0].color;
  for (const t of [...th].sort((a, b) => a.value - b.value)) if (v >= t.value) c = t.color;
  return c;
}

function mapped(v: number, opts: VizOptions) {
  const m = opts.mappings?.find((x) => x.value === String(v) || (x.value.includes("-") && (() => { const [a, b] = x.value.split("-").map(Number); return v >= a && v <= b; })()));
  return m ? { text: m.text, color: m.color } : { text: fmtValue(v, opts.unit, opts.decimals), color: undefined };
}

function niceTicks(lo: number, hi: number, n = 4) {
  if (hi === lo) hi = lo + 1;
  const raw = (hi - lo) / n, mag = Math.pow(10, Math.floor(Math.log10(raw)));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? raw;
  const out: number[] = [];
  for (let v = Math.floor(lo / step) * step; v <= hi + step / 2; v += step) out.push(+v.toFixed(10));
  return out;
}

function Legend({ series, hidden, toggle, opts, values }: { series: Named[]; hidden: Set<string>; toggle: (n: string, solo: boolean) => void; opts: VizOptions; values?: boolean }) {
  if (opts.legend === "hidden" || series.length < 2) return null;
  return (
    <div className={"ob-legend" + (opts.legend === "right" ? " right" : "")}>
      {series.map((s) => (
        <button key={s.name} className={hidden.has(s.name) ? "off" : ""} onClick={(e) => toggle(s.name, !(e.metaKey || e.ctrlKey))} title={t("Click to show only this series, Ctrl+click to switch it on or off")}>
          <i style={{ background: s.color }} />{s.name}{values && <span className="muted"> {fmtValue(reduceSeries(s, opts.reduce), opts.unit, opts.decimals)}</span>}
        </button>
      ))}
    </div>
  );
}

function useHidden() {
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  return { hidden, toggle: (all: string[]) => (n: string, solo: boolean) => {
    setHidden((h) => {
      if (solo) { const only = all.filter((x) => x !== n); const isSolo = only.every((x) => h.has(x)) && !h.has(n); return isSolo ? new Set() : new Set(only); }
      const c = new Set(h); c.has(n) ? c.delete(n) : c.add(n); return c;
    });
  } };
}

/** Lines, bars, area or points over time. */
export function TimeChart({ series, from, to, step, opts = {}, marks = [], onZoom, height = 200, onPick }: {
  series: Named[]; from: number; to: number; step: number; opts?: VizOptions; marks?: Mark[]; onZoom?: (from: number, to: number) => void; height?: number;
  onPick?: (s: Named, t: number) => void;
}) {
  const { hidden, toggle } = useHidden();
  const [hover, setHover] = useState<number | null>(null);
  const [drag, setDrag] = useState<{ a: number; b: number } | null>(null);
  const ref = useRef<SVGSVGElement>(null);
  const W = 800, H = height, padL = 48, padR = 8, padT = 8, padB = 22;
  const shown = series.filter((s) => !hidden.has(s.name));
  const times = useMemo(() => { const ts: number[] = []; for (let t = Math.floor(from / step) * step + step; t <= to + step - 1; t += step) ts.push(t); return ts; }, [from, to, step]);
  const style = opts.style ?? "lines";
  const stacked = opts.stack || style === "bars" && shown.length > 1 && opts.stack !== false;
  const val = (s: Series, t: number) => s.points.find((p) => p.t === t)?.v;
  const index = useMemo(() => shown.map((s) => new Map(s.points.map((p) => [p.t, p.v]))), [shown]);
  const stackBase = (si: number, t: number) => { let b = 0; for (let j = 0; j < si; j++) b += index[j].get(t) ?? 0; return b; };
  let lo = opts.min ?? 0, hi = opts.max ?? 0;
  if (opts.max == null) for (const t of times) {
    if (stacked) hi = Math.max(hi, shown.reduce((a, _, i) => a + (index[i].get(t) ?? 0), 0));
    else for (const m of index) { const v = m.get(t); if (v != null) { hi = Math.max(hi, v); if (opts.min == null) lo = Math.min(lo, v); } }
  }
  for (const th of opts.showThresholds ? opts.thresholds ?? [] : []) hi = Math.max(hi, th.value);
  const ticks = niceTicks(lo, hi || 1);
  const top = opts.max ?? ticks[ticks.length - 1], bot = opts.min ?? ticks[0];
  const x = (t: number) => padL + ((t - from) / Math.max(1, to - from)) * (W - padL - padR);
  const y = (v: number) => padT + (H - padT - padB) * (1 - (v - bot) / Math.max(1e-9, top - bot));
  const bw = Math.max(1, ((W - padL - padR) * step) / Math.max(1, to - from) - 2);
  const xt = niceTimeTicks(from, to);
  const toT = (clientX: number) => {
    const r = ref.current!.getBoundingClientRect();
    const px = ((clientX - r.left) / r.width) * W;
    return from + ((px - padL) / (W - padL - padR)) * (to - from);
  };
  const nearest = (t: number) => times.reduce((a, b) => (Math.abs(b - t) < Math.abs(a - t) ? b : a), times[0]);
  return (
    <div className={"ob-chart" + (opts.legend === "right" ? " lr" : "")}>
      <div className="ob-plot">
        <svg ref={ref} viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" width="100%" height={H} role="img"
          onMouseMove={(e) => { const t = toT(e.clientX); setHover(times.length ? nearest(t) : null); if (drag) setDrag({ ...drag, b: t }); }}
          onMouseLeave={() => { setHover(null); setDrag(null); }}
          onMouseDown={(e) => onZoom && setDrag({ a: toT(e.clientX), b: toT(e.clientX) })}
          onMouseUp={() => {
            if (drag && onZoom && Math.abs(drag.b - drag.a) > step) onZoom(Math.min(drag.a, drag.b), Math.max(drag.a, drag.b));
            else if (hover != null && onPick && shown[0]) onPick(shown[0], hover);
            setDrag(null);
          }}>
          {ticks.filter((t) => t >= bot && t <= top).map((t) => <g key={t}><line x1={padL} x2={W - padR} y1={y(t)} y2={y(t)} className="grid" /><text x={padL - 6} y={y(t) + 3} textAnchor="end" className="tick">{fmtValue(t, opts.unit, opts.decimals)}</text></g>)}
          {xt.map((t) => <text key={t} x={x(t)} y={H - 6} textAnchor="middle" className="tick">{fmtTime(t, to - from)}</text>)}
          {opts.showThresholds && (opts.thresholds ?? []).filter((t) => t.value > bot && t.value < top).map((t, i) => <line key={i} x1={padL} x2={W - padR} y1={y(t.value)} y2={y(t.value)} stroke={t.color} strokeDasharray="4 3" />)}
          {shown.map((s, si) => {
            if (style === "bars") return <g key={s.name}>{times.map((t) => { const v = index[si].get(t); if (v == null) return null;
              const b = stacked ? stackBase(si, t) : 0; const w = stacked ? bw : bw / shown.length; const ox = stacked ? 0 : si * w;
              return <rect key={t} x={x(t) - bw / 2 + ox} y={y(b + v)} width={Math.max(1, w - 1)} height={Math.max(0, y(b) - y(b + v))} fill={s.color} />; })}</g>;
            const pts = times.filter((t) => index[si].has(t) || stacked).map((t) => [x(t), y((stacked ? stackBase(si, t) : 0) + (index[si].get(t) ?? 0))] as const);
            if (!pts.length) return null;
            const d = pts.map((p, i) => `${i ? "L" : "M"}${p[0]},${p[1]}`).join("");
            const fill = style === "area" || stacked || (opts.fill ?? 0) > 0;
            const base = stacked ? times.filter((t) => index[si].has(t) || stacked).map((t) => [x(t), y(stackBase(si, t))] as const).reverse() : [[pts[pts.length - 1][0], y(Math.max(bot, 0))], [pts[0][0], y(Math.max(bot, 0))]] as const;
            return <g key={s.name}>
              {fill && <path d={d + base.map((p) => `L${p[0]},${p[1]}`).join("") + "Z"} fill={s.color} opacity={(opts.fill ?? 20) / 100} />}
              {style !== "points" && <path d={d} fill="none" stroke={s.color} strokeWidth={opts.lineWidth ?? 2} vectorEffect="non-scaling-stroke" strokeLinejoin="round" />}
              {(style === "points" || pts.length === 1) && pts.map((p, i) => <circle key={i} cx={p[0]} cy={p[1]} r={3} fill={s.color} />)}
            </g>;
          })}
          {marks.map((m, i) => <g key={i}><line x1={x(m.t)} x2={x(m.t)} y1={padT} y2={H - padB} stroke={m.color ?? "var(--series-4)"} strokeDasharray="3 3" vectorEffect="non-scaling-stroke" /><title>{m.text}</title></g>)}
          {hover != null && <line x1={x(hover)} x2={x(hover)} y1={padT} y2={H - padB} className="grid" />}
          {drag && <rect x={Math.min(x(drag.a), x(drag.b))} y={padT} width={Math.abs(x(drag.b) - x(drag.a))} height={H - padT - padB} fill="var(--cds-interactive)" opacity={0.12} />}
        </svg>
        {hover != null && !drag && (
          <div className="tip ob-tip" style={{ left: `${(x(hover) / W) * 100}%` }}>
            <b>{new Date(hover).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })}</b>
            {shown.map((s) => <div key={s.name}><i style={{ background: s.color }} />{s.name}: {fmtValue(val(s, hover) ?? NaN, opts.unit, opts.decimals)}</div>)}
            {marks.filter((m) => Math.abs(m.t - hover) <= step / 2).map((m, i) => <div key={"m" + i} className="small">▲ {m.text}</div>)}
          </div>
        )}
      </div>
      <Legend series={series} hidden={hidden} toggle={toggle(series.map((s) => s.name))} opts={opts} values />
    </div>
  );
}

function niceTimeTicks(from: number, to: number) {
  const span = to - from;
  const steps = [6e4, 3e5, 9e5, 18e5, 36e5, 108e5, 216e5, 432e5, 864e5, 1728e5, 6048e5, 2592e6, 7776e6];
  const st = steps.find((s) => span / s <= 7) ?? 31536e6;
  const tz = new Date().getTimezoneOffset() * 6e4;
  const out: number[] = [];
  for (let t = Math.ceil((from - tz) / st) * st + tz; t <= to; t += st) out.push(t);
  return out;
}

/** One big value per series, optionally with a sparkline. */
export function Stat({ series, opts = {} }: { series: Named[]; opts?: VizOptions }) {
  if (!series.length) return <div className="small muted">{t("No data")}</div>;
  return (
    <div className={"ob-stats" + (opts.orientation === "vertical" ? " v" : "")}>
      {series.map((s) => {
        const v = reduceSeries(s, opts.reduce);
        const m = mapped(v, opts);
        const c = m.color ?? thresholdColor(v, opts.thresholds) ?? "var(--cds-text-primary)";
        const pts = s.points.map((p) => p.v);
        const mx = Math.max(...pts, 1e-9), mn = Math.min(...pts, 0);
        return (
          <div key={s.name} className="ob-stat" title={s.name}>
            {series.length > 1 && <span className="small muted">{s.name}</span>}
            <span className="ob-big" style={{ color: c }}>{m.text}</span>
            {opts.graph !== false && pts.length > 1 && <svg viewBox="0 0 100 24" preserveAspectRatio="none" className="ob-spark"><polyline fill="none" stroke={c} strokeWidth={1.5} vectorEffect="non-scaling-stroke" points={pts.map((v, i) => `${(i / (pts.length - 1)) * 100},${22 - ((v - mn) / (mx - mn || 1)) * 20}`).join(" ")} /></svg>}
          </div>
        );
      })}
    </div>
  );
}

export function Gauge({ series, opts = {} }: { series: Named[]; opts?: VizOptions }) {
  const min = opts.min ?? 0, max = opts.max ?? 100;
  return (
    <div className="ob-stats">
      {series.map((s) => {
        const v = reduceSeries(s, opts.reduce);
        const f = Math.max(0, Math.min(1, (v - min) / (max - min || 1)));
        const c = thresholdColor(v, opts.thresholds) ?? s.color;
        const arc = (a: number) => { const ang = Math.PI * (1 - a); return [60 + 48 * Math.cos(ang), 60 - 48 * Math.sin(ang)]; };
        const [ex, ey] = arc(f);
        return (
          <div key={s.name} className="ob-gauge" title={s.name}>
            <svg viewBox="0 0 120 70"><path d="M12,60 A48,48 0 0 1 108,60" fill="none" stroke="var(--cds-layer-02)" strokeWidth={10} />
              {f > 0 && <path d={`M12,60 A48,48 0 0 1 ${ex},${ey}`} fill="none" stroke={c} strokeWidth={10} />}
              <text x={60} y={58} textAnchor="middle" className="ob-gv">{mapped(v, opts).text}</text></svg>
            {series.length > 1 && <span className="small muted">{s.name}</span>}
          </div>
        );
      })}
    </div>
  );
}

export function BarGauge({ series, opts = {} }: { series: Named[]; opts?: VizOptions }) {
  const vals = series.map((s) => reduceSeries(s, opts.reduce));
  const max = opts.max ?? Math.max(...vals, 1e-9), min = opts.min ?? 0;
  return (
    <div className="ob-bars">
      {series.map((s, i) => {
        const f = Math.max(0, Math.min(1, (vals[i] - min) / (max - min || 1)));
        return <div key={s.name} className="ob-bar" title={`${s.name}: ${fmtValue(vals[i], opts.unit)}`}>
          <span className="ob-bn">{s.name}</span>
          <span className="ob-bt"><i style={{ width: `${f * 100}%`, background: thresholdColor(vals[i], opts.thresholds) ?? s.color }} /></span>
          <span className="r">{mapped(vals[i], opts).text}</span>
        </div>;
      })}
    </div>
  );
}

export function Pie({ series, opts = {}, onPick }: { series: Named[]; opts?: VizOptions; onPick?: (s: Named) => void }) {
  const { hidden, toggle } = useHidden();
  const [hv, setHv] = useState<string | null>(null);
  const shown = series.filter((s) => !hidden.has(s.name));
  const vals = shown.map((s) => Math.max(0, reduceSeries(s, opts.reduce) || 0));
  const total = vals.reduce((a, b) => a + b, 0) || 1;
  let a0 = -Math.PI / 2;
  const r = 60, ri = opts.donut === false ? 0 : 34;
  return (
    <div className={"ob-chart" + (opts.legend !== "bottom" ? " lr" : "")}>
      <div className="ob-plot ob-pie">
        <svg viewBox="0 0 140 140">
          {shown.map((s, i) => {
            const a1 = a0 + (vals[i] / total) * Math.PI * 2;
            const big = a1 - a0 > Math.PI ? 1 : 0;
            const p = (ang: number, rr: number) => `${70 + rr * Math.cos(ang)},${70 + rr * Math.sin(ang)}`;
            const d = vals[i] >= total ? `M${p(0, r)}A${r},${r} 0 1 1 ${p(Math.PI * 1.999, r)}Z` :
              `M${p(a0, r)}A${r},${r} 0 ${big} 1 ${p(a1, r)}` + (ri ? `L${p(a1, ri)}A${ri},${ri} 0 ${big} 0 ${p(a0, ri)}Z` : `L70,70Z`);
            a0 = a1;
            return <path key={s.name} d={d} fill={s.color} stroke="var(--cds-layer-01)" strokeWidth={1.5} opacity={hv && hv !== s.name ? 0.5 : 1}
              onMouseEnter={() => setHv(s.name)} onMouseLeave={() => setHv(null)} onClick={() => onPick?.(s)} style={{ cursor: onPick ? "pointer" : undefined }} />;
          })}
          {ri > 0 && <text x={70} y={74} textAnchor="middle" className="ob-gv">{fmtValue(hv ? vals[shown.findIndex((s) => s.name === hv)] : total, opts.unit)}</text>}
        </svg>
        {hv && <div className="tip ob-tip" style={{ left: "50%" }}><b>{hv}</b><div>{fmtValue(vals[shown.findIndex((s) => s.name === hv)], opts.unit)}, {Math.round((vals[shown.findIndex((s) => s.name === hv)] / total) * 100)}%</div></div>}
      </div>
      <Legend series={series} hidden={hidden} toggle={toggle(series.map((s) => s.name))} opts={{ ...opts, legend: opts.legend ?? "right" }} values />
    </div>
  );
}

/** Series × time buckets, colour by value. */
export function Heatmap({ series, from, to, step, opts = {} }: { series: Named[]; from: number; to: number; step: number; opts?: VizOptions }) {
  const [hv, setHv] = useState<{ s: string; t: number; v: number } | null>(null);
  let st = step, times: number[] = [];
  const build = () => { times = []; for (let t = Math.floor(from / st) * st + st; t <= to + st - 1; t += st) times.push(t); };
  build();
  while (times.length > 60) { st *= 2; build(); } // keep cells readable
  const max = Math.max(1e-9, ...series.map((s) => Math.max(0, ...times.map((t) => s.points.filter((p) => p.t > t - st && p.t <= t).reduce((a, p) => a + p.v, 0)))));
  const cell = (s: Named, t: number) => s.points.filter((p) => p.t > t - st && p.t <= t).reduce((a, p) => a + p.v, 0);
  return (
    <div className="ob-heat" onMouseLeave={() => setHv(null)}>
      <div className="ob-hgrid" style={{ gridTemplateColumns: `minmax(80px, max-content) repeat(${times.length}, minmax(3px, 1fr))` }}>
        {series.map((s) => [
          <span key={s.name} className="ob-hn" title={s.name}>{s.name}</span>,
          ...times.map((t) => { const v = cell(s, t); return <i key={s.name + t} onMouseEnter={() => setHv({ s: s.name, t, v })}
            style={{ background: thresholdColor(v, opts.thresholds) ?? "var(--series-2)", opacity: v ? 0.2 + 0.8 * (v / max) : 0.06 }} />; }),
        ])}
      </div>
      <div className="ob-hx small muted"><span>{fmtTime(from, to - from)}</span><span>{fmtTime(to, to - from)}</span></div>
      {hv && <div className="small ob-hv"><b>{hv.s}</b>, {new Date(hv.t).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })}: {fmtValue(hv.v, opts.unit)}</div>}
    </div>
  );
}

/** Distribution of all values across series. */
export function Histogram({ series, opts = {} }: { series: Named[]; opts?: VizOptions }) {
  const vals = series.flatMap((s) => s.points.map((p) => p.v)).filter((v) => !isNaN(v));
  if (!vals.length) return <div className="small muted">{t("No data")}</div>;
  const n = opts.buckets ?? 20, lo = Math.min(...vals), hi = Math.max(...vals), w = (hi - lo) / n || 1;
  const counts = Array(n).fill(0);
  for (const v of vals) counts[Math.min(n - 1, Math.floor((v - lo) / w))]++;
  const data = counts.map((c, i) => ({ x: fmtValue(lo + i * w, opts.unit), v: c }));
  const max = Math.max(...counts);
  return (
    <div className="ob-plot">
      <svg viewBox="0 0 800 180" width="100%" preserveAspectRatio="none">
        {data.map((d, i) => <g key={i}><rect x={40 + i * (760 / n)} y={160 - (d.v / max) * 150} width={760 / n - 2} height={(d.v / max) * 150} fill="var(--series-2)"><title>{`${d.x}: ${d.v}`}</title></rect>
          {i % Math.ceil(n / 8) === 0 && <text x={40 + i * (760 / n)} y={176} className="tick">{d.x}</text>}</g>)}
      </svg>
    </div>
  );
}

/** Table: one row per series (reduced) or per timestamp. */
export function SeriesTable({ series, opts = {}, mode = "series", onPick }: { series: Named[]; opts?: VizOptions; mode?: "series" | "time"; onPick?: (s: Named) => void }) {
  const [sort, setSort] = useState<{ k: string; d: number }>({ k: "value", d: -1 });
  if (mode === "time") {
    const ts = Array.from(new Set(series.flatMap((s) => s.points.map((p) => p.t)))).sort((a, b) => b - a);
    return <div className="db-scroll"><table className="tbl db-tbl"><thead><tr><th>{t("Time")}</th>{series.map((s) => <th key={s.name} className="r">{s.name}</th>)}</tr></thead>
      <tbody>{ts.map((t) => <tr key={t}><td>{new Date(t).toLocaleString(locale(), { dateStyle: "short", timeStyle: "short" })}</td>{series.map((s) => { const v = s.points.find((p) => p.t === t)?.v; return <td key={s.name} className="r" style={cellStyle(v, opts)}>{v == null ? "" : mapped(v, opts).text}</td>; })}</tr>)}</tbody></table></div>;
  }
  const keys = Array.from(new Set(series.flatMap((s) => Object.keys(s.labels)))).sort();
  const rows = series.map((s) => ({ s, value: reduceSeries(s, opts.reduce) }));
  rows.sort((a, b) => sort.k === "value" ? (a.value - b.value) * sort.d : String(a.s.labels[sort.k] ?? "").localeCompare(String(b.s.labels[sort.k] ?? "")) * sort.d);
  const head = (k: string, l: string, r?: boolean) => <th className={r ? "r" : ""} style={{ cursor: "pointer" }} onClick={() => setSort({ k, d: sort.k === k ? -sort.d : -1 })}>{l}{sort.k === k ? (sort.d > 0 ? " ↑" : " ↓") : ""}</th>;
  return <div className="db-scroll"><table className="tbl db-tbl"><thead><tr>{keys.length ? keys.map((k) => <Fragment key={k}>{head(k, k)}</Fragment>) : head("name", t("Series"))}{head("value", t("Value"), true)}</tr></thead>
    <tbody>{rows.map(({ s, value }, ri) => <tr key={ri} onClick={() => onPick?.(s)} style={{ cursor: onPick ? "pointer" : undefined }}>{keys.length ? keys.map((k) => <td key={k}>{s.labels[k]}</td>) : <td>{s.name}</td>}<td className="r" style={cellStyle(value, opts)}>{mapped(value, opts).text}</td></tr>)}</tbody></table></div>;
}

function cellStyle(v: number | undefined, opts: VizOptions) {
  if (v == null) return undefined;
  const c = mapped(v, opts).color ?? thresholdColor(v, opts.thresholds);
  return c ? { background: `color-mix(in srgb, ${c} 22%, transparent)` } : undefined;
}
