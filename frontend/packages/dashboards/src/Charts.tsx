"use client";
// Small charts for the operations views. Colors: categorical series 1/2 and
// the reserved status colors; text always uses text tokens. Every chart has a
// legend and a hover tooltip; the numbers are also shown in tables nearby.
import { useEffect, useRef, useState } from "react";
import { locale } from "@lowcode/core/i18n";
import { apart, wide } from "./labels";

/** earlier: the same figure before, drawn paler. goal: a target, drawn as a mark. own: a figure with a scale of its own. */
export type Series = {
  key: string; label: string; color: string; earlier?: boolean; goal?: boolean; percent?: boolean; own?: boolean;
  /** how a value is written, on the axis as well */ say?: (v: number) => string; axis?: (v: number) => string;
};

/** The room a chart has: it is drawn at that size, so its letters stay readable. */
export function useRoom(height: number, fill?: boolean) {
  const ref = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState({ W: 640, H: height });
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const o = new ResizeObserver(() => {
      const box = fill ? el.closest<HTMLElement>("[data-room]") : null;
      const above = box ? el.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop : 0;
      const W = Math.max(220, Math.round(el.clientWidth)), H = box ? Math.max(120, Math.floor(box.clientHeight - above - 2)) : height;
      setRoom((r) => (r.W === W && r.H === H ? r : { W, H }));
    });
    o.observe(el);
    const box = fill && el.closest<HTMLElement>("[data-room]");
    if (box) o.observe(box);
    return () => o.disconnect();
  }, [height, fill]);
  return { ref, ...room };
}

export type Row = { x: string; values: Record<string, number> };
const full = (v: number) => v.toLocaleString(locale(), { maximumFractionDigits: 2 });
export const said = (v: number, s: Series) => s.say?.(v) ?? full(v) + (s.percent ? "%" : "");
export const PALE = 0.45;
/** The legend: a target is a line, an earlier figure is paler. */
export const Legend = ({ series }: { series: Series[] }) => <div className="legend">{series.map((s) => <span key={s.key}><i className={s.goal ? "goal" : undefined} style={{ background: s.color, opacity: s.earlier ? PALE : 1 }} />{s.label}</span>)}</div>;
/**
 * An axis with 0 on it that fits every value, below 0 as well. Percentages
 * beside other figures are drawn times `pc`, so 100% is as high as the largest
 * of those: beside millions they would be nothing.
 */
export function scale(data: Row[], series: Series[]) {
  const aside = (s: Series) => !!(s.percent || s.own), own = series.find((s) => s.own);
  const most = (side: boolean) => Math.max(0, ...data.flatMap((d) => series.filter((s) => aside(s) === side).map((s) => Math.abs(d.values[s.key] ?? 0))));
  const mixed = series.some(aside) && !series.every(aside) && most(false) > 0 && (!own || most(true) > 0);
  const pc = mixed ? most(false) / (own ? most(true) : Math.max(100, most(true))) : 1;
  const all = data.flatMap((d) => series.map((s) => (d.values[s.key] ?? 0) * (aside(s) ? pc : 1)));
  const max = Math.max(0, ...all), min = Math.min(0, ...all), size = niceStep(Math.max(1, max - min));
  const top = Math.max(Math.ceil(max / size), min < 0 ? 0 : 1) * size, low = Math.floor(min / size) * size;
  return { top, low, mixed, at: (d: Row, s: Series) => (d.values[s.key] ?? 0) * (aside(s) ? pc : 1), share: (v: number) => (own ? (own.axis ?? short)(Math.round((v / pc) * 100) / 100) : `${Math.round(v / pc)}%`),
    say: (series.find((s) => !aside(s)) ?? series[0])?.axis ?? short, ticks: Array.from({ length: Math.round((top - low) / size) + 1 }, (_, i) => low + i * size) };
}
/** 1,200,000 on an axis is 1.2M. */
export const short = (v: number) => (Math.abs(v) < 10000 ? full(v) : v.toLocaleString("en-US", { notation: "compact", maximumFractionDigits: 1 }));

/** Makes one place on the axis a button, by mouse and by keyboard: its largest value opens. */
export function picks(i: number, d: Row, series: Series[], xLabel: (x: string) => string, hover: (i: number | null) => void, onPick?: (i: number, j: number) => void) {
  const vals = series.map((s) => d.values[s.key] ?? 0), size = vals.map((v, j) => (series[j].goal ? 0 : Math.abs(v))), top = size.indexOf(Math.max(...size));
  if (!onPick || !size[top]) return {};
  return {
    role: "button", tabIndex: 0, className: "pick", "aria-label": `${xLabel(d.x)}: ${series.map((s, j) => `${s.label} ${said(vals[j], s)}`).join(", ")}`,
    onClick: () => onPick(i, top), onFocus: () => hover(i), onBlur: () => hover(null),
    onKeyDown: (ev: React.KeyboardEvent) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); onPick(i, top); } },
  };
}

export function GroupedBars({ data, series, height = 180, fill, xLabel, onPick }: {
  data: { x: string; values: Record<string, number> }[]; series: Series[]; height?: number; fill?: boolean; xLabel: (x: string) => string; onPick?: (i: number, j: number) => void;
}) {
  const [hover, setHover] = useState<number | null>(null);
  const { ref, W, H } = useRoom(height, fill);
  const { top, low, ticks, mixed, at, share, say } = scale(data, series), padR = mixed ? 42 : 0;
  // few enough bars carry their figure themselves, and the axis is left out
  const one = series.filter((s) => !s.goal).length === 1 ? series.find((s) => !s.goal) : undefined, told = one && !mixed && low === 0 ? data.map((d) => (d.values[one.key] ? (one.axis ?? one.say ?? short)(d.values[one.key]) + (one.percent && !one.say ? "%" : "") : "")) : undefined;
  const direct = !!told && Math.max(0, ...told.map((x) => wide(x))) + 6 <= (W - 8) / Math.max(1, data.length);
  const padL = direct ? 0 : Math.max(28, ...ticks.map((x) => wide(say(x)) + 10)), padB = 24, padT = direct ? 20 : 10;
  const gw = (W - padL - padR) / Math.max(1, data.length);
  // bars fill most of each day's slot so a single busy day stays readable
  const bars = series.filter((s) => !s.goal), goals = series.filter((s) => s.goal);
  const bw = Math.max(3, Math.min(40, (gw * 0.8) / bars.length - 2));
  const y = (v: number) => padT + (H - padT - padB) * ((top - v) / (top - low));
  const every = Math.max(1, Math.ceil(data.length / Math.max(2, Math.floor((W - padL) / 76))));
  return (
    <div className="chart">
      {series.length > 1 && <Legend series={series} />}
      <div ref={ref} style={{ position: "relative" }}>
        <svg viewBox={`0 0 ${W} ${H}`} height={H} role={onPick ? "group" : "img"} aria-label={series.map((s) => s.label).join(", ")} onMouseLeave={() => setHover(null)}>
          {!direct && ticks.map((t) => (
            <g key={t}>
              <line x1={padL} x2={W - padR} y1={y(t)} y2={y(t)} className="grid" />
              <text x={padL - 6} y={y(t) + 4} textAnchor="end" className="axis">{say(t)}</text>
              {mixed && <text x={W} y={y(t) + 4} textAnchor="end" className="axis">{share(t)}</text>}
            </g>
          ))}
          {data.map((d, i) => {
            const x0 = padL + i * gw + (gw - bars.length * (bw + 2)) / 2;
            return (
              <g key={d.x} onMouseEnter={() => setHover(i)} {...picks(i, d, series, xLabel, setHover, onPick)}>
                <rect x={padL + i * gw} y={padT} width={gw} height={H - padT - padB} fill="transparent" />
                {bars.map((s, j) => {
                  const v = at(d, s), h = Math.abs(y(0) - y(v));
                  return v ? <path key={s.key} d={bar(x0 + j * (bw + 2), y(0), bw, h, v < 0)} fill={s.color} opacity={(hover === null || hover === i ? 1 : 0.45) * (s.earlier ? PALE : 1)} onClick={onPick && ((ev) => { ev.stopPropagation(); onPick(i, series.indexOf(s)); })} /> : null;
                })}
                {bars.every((s) => !(d.values[s.key] ?? 0)) && <line x1={x0} x2={x0 + bars.length * (bw + 2) - 2} y1={y(0) - 1} y2={y(0) - 1} className="zero" />}
                {direct && told[i] && <text x={padL + i * gw + gw / 2} y={y(at(d, one!)) - 6} textAnchor="middle" className="val">{told[i]}</text>}
                {goals.map((s) => <line key={s.key} x1={x0 - 4} x2={x0 + bars.length * (bw + 2) + 2} y1={y(at(d, s))} y2={y(at(d, s))} className="goal" stroke={s.color} />)}
                {i % every === 0 && <text x={padL + i * gw + gw / 2} y={H - 6} textAnchor="middle" className="axis">{xLabel(d.x)}</text>}
              </g>
            );
          })}
          <line x1={padL} x2={W - padR} y1={y(0)} y2={y(0)} className="base" />
        </svg>
        {hover !== null && data[hover] && (
          <div className="tip" style={{ left: `${((padL + hover * gw + gw / 2) / W) * 100}%` }}>
            <b>{xLabel(data[hover].x)}</b>
            {series.map((s) => <div key={s.key}><i style={{ background: s.color, opacity: s.earlier ? PALE : 1 }} />{s.label}<span>{said(data[hover].values[s.key] ?? 0, s)}</span></div>)}
          </div>
        )}
      </div>
    </div>
  );
}

/** Horizontal stacked bar for parts of a whole (e.g. SLA status). */
export function StackBar({ parts, onPick }: { parts: { key: string; label: string; value: number; color: string }[]; onPick?: (key: string) => void }) {
  const total = parts.reduce((a, p) => a + p.value, 0);
  const [hover, setHover] = useState<string | null>(null);
  return (
    <div className="chart">
      <div className="legend">{parts.map((p) => onPick && p.value ? <button type="button" key={p.key} onClick={() => onPick(p.key)}><i style={{ background: p.color }} />{p.label} <b>{full(p.value)}</b></button> : <span key={p.key}><i style={{ background: p.color }} />{p.label} <b>{full(p.value)}</b></span>)}</div>
      <div className="stack" role="img" aria-label={parts.map((p) => `${p.label} ${p.value}`).join(", ")}>
        {total === 0 ? <div className="stack-empty" /> : parts.filter((p) => p.value > 0).map((p) => (
          <div key={p.key} style={{ flex: p.value, background: p.color, opacity: hover && hover !== p.key ? 0.45 : 1 }}
            onClick={onPick && (() => onPick(p.key))} onMouseEnter={() => setHover(p.key)} onMouseLeave={() => setHover(null)} title={`${p.label}: ${p.value} (${Math.round((p.value / total) * 100)}%)`} />
        ))}
      </div>
    </div>
  );
}

export function niceStep(max: number) {
  const raw = max / 4;
  const p = Math.pow(10, Math.floor(Math.log10(raw)));
  const n = raw / p;
  return Math.max(1, (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * p);
}

// bar with 2px rounded data end, flat on the baseline
export function bar(x: number, base: number, w: number, h: number, below = false) {
  if (below) return `M${x},${base}V${base + h}H${x + w}V${base}Z`;
  const r = Math.min(2, w / 2, h);
  const t = base - h;
  return `M${x},${base}V${t + r}Q${x},${t} ${x + r},${t}H${x + w - r}Q${x + w},${t} ${x + w},${t + r}V${base}Z`;
}

/** Lines over a category or time axis; same data shape as GroupedBars. */
export function Lines({ data, series, height = 180, fill, xLabel, onPick }: {
  data: { x: string; values: Record<string, number> }[]; series: Series[]; height?: number; fill?: boolean; xLabel: (x: string) => string; onPick?: (i: number, j: number) => void;
}) {
  const [hover, setHover] = useState<number | null>(null);
  const { ref, W, H } = useRoom(height, fill);
  const { top, low, ticks, mixed, at, share, say } = scale(data, series);
  // a few lines say at their end what they are and where they stand now; more of them have a legend
  const last = data.at(-1), ends = last && !mixed && series.length <= 4 ? series.map((s) => ({ name: series.length > 1 ? s.label : "", val: (s.axis ?? s.say ?? short)(last.values[s.key] ?? 0) + (s.percent && !s.say ? "%" : "") })) : [];
  const room = Math.max(0, ...ends.map((e) => Math.max(wide(e.name), wide(e.val)))) + 14, direct = ends.length > 0 && room <= Math.min(150, W * 0.3) && ends.length * 32 <= H - 32 && data.length > 1;
  const padL = Math.max(28, ...ticks.map((x) => wide(say(x)) + 10)), padB = 24, padT = 10, padR = mixed ? 44 : direct ? room : 8;
  const gx = (W - padL - padR) / Math.max(1, data.length - 1);
  const x = (i: number) => padL + 4 + i * gx;
  const y = (v: number) => padT + (H - padT - padB) * ((top - v) / (top - low));
  const every = Math.max(1, Math.ceil(data.length / Math.max(2, Math.floor((W - padL) / 76))));
  // the first and the last name stay in the picture
  const within = (at: number, half: number) => Math.max(half + 1, Math.min(at, W - half - 1));
  const tall = series.length > 1 ? 32 : 16, places = direct ? apart(series.map((s) => y(at(last!, s))), tall, padT + 8, H - padB - (series.length > 1 ? 14 : 0)) : [];
  return (
    <div className="chart">
      {series.length > 1 && !direct && <Legend series={series} />}
      <div ref={ref} style={{ position: "relative" }}>
        <svg viewBox={`0 0 ${W} ${H}`} height={H} role={onPick ? "group" : "img"} aria-label={series.map((s) => s.label).join(", ")} onMouseLeave={() => setHover(null)}>
          {ticks.map((t) => <g key={t}><line x1={padL} x2={W - padR} y1={y(t)} y2={y(t)} className="grid" /><text x={padL - 6} y={y(t) + 3} textAnchor="end" className="tick">{say(t)}</text>{mixed && <text x={W} y={y(t) + 3} textAnchor="end" className="tick">{share(t)}</text>}</g>)}
          {series.map((s) => (
            <polyline key={s.key} fill="none" stroke={s.color} strokeWidth={s.goal ? 1.5 : 2} strokeDasharray={s.goal ? "6 4" : undefined} opacity={s.earlier ? PALE : 1} strokeLinejoin="round"
              points={data.map((d, i) => `${x(i)},${y(at(d, s))}`).join(" ")} />
          ))}
          <line x1={padL} x2={W - padR} y1={y(0)} y2={y(0)} className="base" />
          {/* one point makes no line: it is shown as a point with its value */}
          {data.length === 1 && !direct && series.filter((s) => !s.goal).map((s) => <g key={s.key}><circle cx={x(0)} cy={y(at(data[0], s))} r={5} fill={s.color} opacity={s.earlier ? PALE : 1} /><text x={x(0) + 12} y={y(at(data[0], s)) + 4} className="val">{said(data[0].values[s.key] ?? 0, s)}</text></g>)}
          {direct && series.map((s, j) => <g key={s.key}>
            <circle cx={x(data.length - 1)} cy={y(at(last!, s))} r={3.5} fill={s.color} opacity={s.earlier ? PALE : 1} />
            <text x={W - padR + 10} y={places[j] + 4} className="val">{ends[j].val}</text>{ends[j].name && <text x={W - padR + 10} y={places[j] + 18} className="axis">{ends[j].name}</text>}</g>)}
          {hover !== null && <line x1={x(hover)} x2={x(hover)} y1={padT} y2={H - padB} className="grid" />}
          {data.map((d, i) => (
            <g key={i} {...picks(i, d, series, xLabel, setHover, onPick)}>
              {i % every === 0 && <text x={within(x(i), wide(xLabel(d.x)) / 2)} y={H - 6} textAnchor="middle" className="tick">{xLabel(d.x)}</text>}
              <rect x={x(i) - gx / 2} y={padT} width={Math.max(gx, 8)} height={H - padT - padB} fill="transparent" onMouseEnter={() => setHover(i)} />
              {hover === i && series.map((s, j) => s.goal ? null : <circle key={s.key} onClick={onPick && ((ev) => { ev.stopPropagation(); onPick(i, j); })} cx={x(i)} cy={y(at(d, s))} r={4} fill={s.color} stroke="var(--cds-layer-01)" strokeWidth={2} />)}
            </g>
          ))}
        </svg>
        {hover !== null && data[hover] && (
          <div className="tip" style={{ left: `${(x(hover) / W) * 100}%` }}>
            <b>{xLabel(data[hover].x)}</b>
            {series.map((s) => <div key={s.key}><i style={{ background: s.color, opacity: s.earlier ? PALE : 1 }} />{s.label}<span>{said(data[hover].values[s.key] ?? 0, s)}</span></div>)}
          </div>
        )}
      </div>
    </div>
  );
}

/** Horizontal bars for groups with names: the whole name is read, however long. */
export function NamedBars({ data, series, xLabel, onPick }: { data: Row[]; series: Series[]; xLabel: (x: string) => string; onPick?: (i: number, j: number) => void }) {
  // percentages have a scale of their own: beside millions they would be nothing
  const most = (percent: boolean) => Math.max(...data.flatMap((d) => series.filter((s) => !!s.percent === percent).map((s) => d.values[s.key] ?? 0)), 0) || 1;
  const max = [most(false), Math.max(100, most(true))], long = (v: number, s: Series) => `${(Math.max(0, v) / max[s.percent ? 1 : 0]) * 100}%`;
  const chars = Math.max(4, ...data.flatMap((d) => series.map((s) => said(d.values[s.key] ?? 0, s).length))); // room for the longest number
  return (
    <div className="chart">
      {series.length > 1 && <Legend series={series} />}
      <div className="nb" style={{ "--nb": chars } as React.CSSProperties}>{data.map((d, i) => (
        <div key={i} className="nb-r">
          <span title={xLabel(d.x)}>{xLabel(d.x)}</span>
          <div>{series.map((s, j) => {
            const v = d.values[s.key] ?? 0;
            if (s.goal) return <div key={s.key} className="nb-g" title={`${s.label}: ${said(v, s)}`}><i style={{ width: long(v, s), color: s.color }} /><b>{said(v, s)}</b></div>;
            const inner = <><i style={{ width: long(v, s), background: s.color, opacity: s.earlier ? PALE : 1 }} /><b>{said(v, s)}</b></>;
            return onPick && v ? <button type="button" key={s.key} aria-label={`${xLabel(d.x)}, ${s.label}: ${said(v, s)}`} onClick={() => onPick(i, j)}>{inner}</button> : <div key={s.key}>{inner}</div>;
          })}</div>
        </div>
      ))}</div>
    </div>
  );
}
