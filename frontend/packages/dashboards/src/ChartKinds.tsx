"use client";
// More ways to draw the figures of a dashboard: parts of a whole, a gauge, a
// heat map, boxes, a radar and a flow. They take the same rows and series as
// Charts.tsx. Every mark that opens something is a button with its figures as
// name; the panel puts a table behind each chart for whoever does not see it.
import { useState } from "react";
import { t } from "@lowcode/core/i18n";
import { tiles } from "./kinds";
import { bar, Legend, PALE, picks, Row, said, scale, Series, useRoom } from "./Charts";

type Pick = (i: number, j: number) => void;
type P = { data: Row[]; series: Series[]; xLabel: (x: string) => string; onPick?: Pick };
const val = (d: Row, s: Series) => d.values[s.key] ?? 0;
/** A share of a whole in %, with one decimal where it is small. */
const pct = (v: number, of: number) => { const x = of ? (v / of) * 100 : 0; return `${x > 0 && x < 10 ? Math.round(x * 10) / 10 : Math.round(x)}%`; };
/** Colours of the groups: five of the series, then the same paler. */
export const partColor = (i: number) => { const c = `var(--series-${(i % 5) + 1})`; return i < 5 ? c : `color-mix(in srgb, ${c} 50%, var(--cds-layer-01))`; };
const press = (go?: () => void) => (go ? { role: "button", tabIndex: 0, className: "ck-pick", onClick: go, onKeyDown: (ev: React.KeyboardEvent) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); go(); } } } : {});

/** Bars made of parts; `whole`: each one drawn to 100 %. Names beside them, or time below. */
export function PiledBars({ data, series, xLabel, onPick, whole, time }: P & { whole?: boolean; time?: boolean }) {
  const parts = series.filter((s) => !s.goal && !s.earlier), sum = (d: Row) => parts.reduce((a, s) => a + Math.max(0, val(d, s)), 0);
  if (!time) {
    const most = Math.max(...data.map(sum), 0) || 1;
    const long = Math.max(4, ...data.map((d) => said(sum(d), parts[0]).length));
    return <div className="chart"><Legend series={parts} /><div className="nb" style={{ "--nb": long } as React.CSSProperties}>{data.map((d, i) => { const all = sum(d); return (
      <div key={i} className="nb-r"><span title={xLabel(d.x)}>{xLabel(d.x)}</span>
        <div className="ck-row"><div className="ck-pile" style={{ width: whole ? "100%" : `${(all / most) * 100}%` }}>{parts.map((s, j) => {
          const v = Math.max(0, val(d, s)), name = `${xLabel(d.x)}, ${s.label}: ${said(v, s)}${whole ? ` (${pct(v, all)})` : ""}`;
          if (!v) return null;
          const p = { title: name, style: { flex: v, background: s.color } };
          return onPick ? <button type="button" key={s.key} {...p} aria-label={name} onClick={() => onPick(i, series.indexOf(s))} /> : <i key={s.key} {...p} />;
        })}</div>{!whole && <b>{said(all, parts[0])}</b>}</div></div>); })}</div></div>;
  }
  const rows = whole ? data.map((d) => ({ x: d.x, values: Object.fromEntries(parts.map((s) => [s.key, sum(d) ? (Math.max(0, val(d, s)) / sum(d)) * 100 : 0])) })) : data;
  return <PiledTime data={data} drawn={rows} series={parts} all={series} whole={whole} xLabel={xLabel} onPick={onPick} />;
}

function PiledTime({ data, drawn, series, all, whole, xLabel, onPick, area }: P & { drawn: Row[]; all: Series[]; whole?: boolean; area?: boolean }) {
  const { ref, W, H } = useRoom(180, true);
  const [hover, setHover] = useState<number | null>(null);
  const padL = 40, padB = 22, padT = 8, flat = [{ key: "all", label: "", color: "", axis: whole ? (v: number) => `${v}%` : series[0]?.axis }];
  const piles = drawn.map((d) => ({ x: d.x, values: { all: series.reduce((a, s) => a + Math.max(0, val(d, s)), 0) } }));
  const { top: most, ticks, say } = scale(piles, flat), top = whole ? 100 : most;
  const n = data.length, gw = (W - padL) / Math.max(1, n), bw = Math.min(48, gw * 0.75);
  const y = (v: number) => padT + (H - padT - padB) * (1 - v / top), cx = (i: number) => padL + i * gw + gw / 2;
  const every = Math.max(1, Math.ceil(n / Math.max(2, Math.floor((W - padL) / 76))));
  const low = (i: number, j: number) => series.slice(0, j).reduce((a, s) => a + Math.max(0, val(drawn[i], s)), 0);
  return (
    <div className="chart"><Legend series={series} /><div ref={ref} style={{ position: "relative" }}>
      <svg viewBox={`0 0 ${W} ${H}`} height={H} role={onPick ? "group" : "img"} aria-label={series.map((s) => s.label).join(", ")} onMouseLeave={() => setHover(null)}>
        {ticks.filter((v) => v <= top).map((v) => <g key={v}><line x1={padL} x2={W} y1={y(v)} y2={y(v)} className="grid" /><text x={padL - 6} y={y(v) + 4} textAnchor="end" className="axis">{whole ? `${v}%` : say(v)}</text></g>)}
        {area && series.map((s, j) => <g key={s.key}>
          <polygon fill={s.color} opacity={0.3} points={[...drawn.map((d, i) => `${cx(i)},${y(low(i, j) + Math.max(0, val(d, s)))}`), ...drawn.map((_, i) => `${cx(n - 1 - i)},${y(low(n - 1 - i, j))}`)].join(" ")} />
          <polyline fill="none" stroke={s.color} strokeWidth={2} strokeLinejoin="round" points={drawn.map((d, i) => `${cx(i)},${y(low(i, j) + Math.max(0, val(d, s)))}`).join(" ")} /></g>)}
        {drawn.map((d, i) => <g key={i} onMouseEnter={() => setHover(i)} {...picks(i, data[i], all, xLabel, setHover, onPick)}>
          <rect x={padL + i * gw} y={padT} width={gw} height={H - padT - padB} fill="transparent" />
          {series.map((s, j) => { const v = Math.max(0, val(d, s)), go = onPick && ((ev: React.MouseEvent) => { ev.stopPropagation(); onPick(i, all.indexOf(s)); });
            if (area) return hover === i ? <circle key={s.key} cx={cx(i)} cy={y(low(i, j) + v)} r={4} fill={s.color} stroke="var(--cds-layer-01)" strokeWidth={2} onClick={go} /> : null;
            return v ? <path key={s.key} d={bar(cx(i) - bw / 2, y(low(i, j)) - (j ? 1 : 0), bw, Math.max(1, y(0) - y(v) - (j ? 1 : 0)))} fill={s.color} opacity={hover === null || hover === i ? 1 : 0.45} onClick={go} /> : null; })}
          {i % every === 0 && <text x={cx(i)} y={H - 6} textAnchor="middle" className="axis">{xLabel(d.x)}</text>}
        </g>)}
        <line x1={padL} x2={W} y1={y(0)} y2={y(0)} className="base" />
      </svg>
      {hover !== null && data[hover] && <div className="tip" style={{ left: `${(cx(hover) / W) * 100}%` }}><b>{xLabel(data[hover].x)}</b>
        {series.map((s) => <div key={s.key}><i style={{ background: s.color }} />{s.label}<span>{said(val(data[hover], s), s)}{whole ? `, ${pct(val(drawn[hover], s), 100)}` : ""}</span></div>)}</div>}
    </div></div>
  );
}

/** Lines filled down to 0, or to the part below. */
export function Areas({ data, series, xLabel, onPick }: P) {
  return <PiledTime area data={data} drawn={data} series={series.filter((s) => !s.goal && !s.earlier)} all={series} xLabel={xLabel} onPick={onPick} />;
}

/** Bars, and one figure as a line over them on a scale of its own. */
export function BarsAndLine({ data, series, line, xLabel, onPick }: P & { line: string }) {
  const [hover, setHover] = useState<number | null>(null);
  const { ref, W, H } = useRoom(180, true);
  const all = series.map((s) => (s.key === line && !s.percent ? { ...s, own: true } : s)), over = all.find((s) => s.key === line), bars = all.filter((s) => s.key !== line && !s.goal), goals = all.filter((s) => s.goal);
  const padL = 40, padB = 22, padT = 8, { top, low, ticks, mixed, at, share, say } = scale(data, all), padR = mixed ? 44 : 0;
  const gw = (W - padL - padR) / Math.max(1, data.length), bw = Math.max(3, Math.min(40, (gw * 0.7) / Math.max(1, bars.length) - 2));
  const y = (v: number) => padT + (H - padT - padB) * ((top - v) / (top - low)), cx = (i: number) => padL + i * gw + gw / 2;
  const every = Math.max(1, Math.ceil(data.length / Math.max(2, Math.floor((W - padL) / 90))));
  return (
    <div className="chart"><Legend series={all} /><div ref={ref} style={{ position: "relative" }}>
      <svg viewBox={`0 0 ${W} ${H}`} height={H} role={onPick ? "group" : "img"} aria-label={all.map((s) => s.label).join(", ")} onMouseLeave={() => setHover(null)}>
        {ticks.map((v) => <g key={v}><line x1={padL} x2={W - padR} y1={y(v)} y2={y(v)} className="grid" /><text x={padL - 6} y={y(v) + 4} textAnchor="end" className="axis">{say(v)}</text>{mixed && <text x={W} y={y(v) + 4} textAnchor="end" className="axis">{share(v)}</text>}</g>)}
        {data.map((d, i) => { const x0 = cx(i) - (bars.length * (bw + 2)) / 2; return <g key={i} onMouseEnter={() => setHover(i)} {...picks(i, d, all, xLabel, setHover, onPick)}>
          <rect x={padL + i * gw} y={padT} width={gw} height={H - padT - padB} fill="transparent" />
          {bars.map((s, j) => { const v = at(d, s); return v ? <path key={s.key} d={bar(x0 + j * (bw + 2), y(0), bw, Math.abs(y(0) - y(v)), v < 0)} fill={s.color} opacity={(hover === null || hover === i ? 1 : 0.45) * (s.earlier ? PALE : 1)} onClick={onPick && ((ev) => { ev.stopPropagation(); onPick(i, all.indexOf(s)); })} /> : null; })}
          {goals.map((s) => <line key={s.key} x1={x0 - 4} x2={x0 + bars.length * (bw + 2) + 2} y1={y(at(d, s))} y2={y(at(d, s))} className="goal" stroke={s.color} />)}
          {i % every === 0 && <text x={cx(i)} y={H - 6} textAnchor="middle" className="axis">{xLabel(d.x)}</text>}
        </g>; })}
        {over && <polyline pointerEvents="none" fill="none" stroke={over.color} strokeWidth={2} strokeLinejoin="round" points={data.map((d, i) => `${cx(i)},${y(at(d, over))}`).join(" ")} />}
        {over && data.map((d, i) => <circle key={i} cx={cx(i)} cy={y(at(d, over))} r={3.5} fill={over.color} stroke="var(--cds-layer-01)" strokeWidth={1.5} onMouseEnter={() => setHover(i)} onClick={onPick && (() => onPick(i, all.indexOf(over)))} />)}
        <line x1={padL} x2={W - padR} y1={y(0)} y2={y(0)} className="base" />
      </svg>
      {hover !== null && data[hover] && <div className="tip" style={{ left: `${(cx(hover) / W) * 100}%` }}><b>{xLabel(data[hover].x)}</b>
        {all.map((s) => <div key={s.key}><i style={{ background: s.color, opacity: s.earlier ? PALE : 1 }} />{s.label}<span>{said(val(data[hover], s), s)}</span></div>)}</div>}
    </div></div>
  );
}

/** One part of a whole, with what a press opens. */
export type Part = { label: string; value: number; color: string; said: string; rest?: boolean; go?: () => void };

/** A ring of parts; each one named beside it with its figure and share. */
export function Donut({ parts, total }: { parts: Part[]; total: string }) {
  const [hv, setHv] = useState<number | null>(null);
  const all = parts.reduce((a, p) => a + Math.max(0, p.value), 0);
  let a0 = -Math.PI / 2;
  const at = (a: number, r: number) => `${70 + r * Math.cos(a)},${70 + r * Math.sin(a)}`;
  return <div className="ck-donut-c"><div className="ck-donut">
    <svg viewBox="0 0 140 140" role="img" aria-label={parts.map((p) => `${p.label} ${p.said}`).join(", ")}>
      {parts.map((p, i) => {
        const v = Math.max(0, p.value), a1 = a0 + (all ? v / all : 0) * Math.PI * 2, big = a1 - a0 > Math.PI ? 1 : 0;
        const d = v >= all ? `M70,8A62,62 0 1 1 69.99,8L69.99,32A38,38 0 1 0 70,32Z` : `M${at(a0, 62)}A62,62 0 ${big} 1 ${at(a1, 62)}L${at(a1, 38)}A38,38 0 ${big} 0 ${at(a0, 38)}Z`;
        a0 = a1;
        return v ? <path key={i} d={d} fill={p.color} stroke="var(--cds-layer-01)" strokeWidth={1.5} opacity={hv === null || hv === i ? 1 : 0.45} onMouseEnter={() => setHv(i)} onMouseLeave={() => setHv(null)} onClick={p.go} style={p.go && { cursor: "pointer" }}><title>{`${p.label}: ${p.said} (${pct(v, all)})`}</title></path> : null;
      })}
      <text x={70} y={74} textAnchor="middle" className="ck-mid" textLength={total.length > 10 ? 70 : undefined} lengthAdjust="spacingAndGlyphs">{total}</text>
    </svg>
    <ul>{parts.map((p, i) => { const inner = <><i style={{ background: p.color }} /><span title={p.label}>{p.label}</span><b>{p.said}</b><small>{pct(Math.max(0, p.value), all)}</small></>;
      return <li key={i} onMouseEnter={() => setHv(i)} onMouseLeave={() => setHv(null)}>{p.go && p.value ? <button type="button" onClick={p.go}>{inner}</button> : <div>{inner}</div>}</li>; })}</ul>
  </div></div>;
}

/** Parts of a whole as boxes: the larger, the more. The words stand on a pale ground, so they are read on every colour. */
export function Boxes({ parts }: { parts: Part[] }) {
  const { ref, W, H } = useRoom(220, true);
  const at = tiles(parts.map((p) => p.value), W, H), all = parts.reduce((a, p) => a + Math.max(0, p.value), 0);
  return <div className="chart"><div ref={ref} className="ck-boxes" style={{ height: H }}>{parts.map((p, i) => {
    const b = at[i], name = `${p.label}: ${p.said} (${pct(p.value, all)})`;
    if (b.w < 1 || b.h < 1) return null;
    const box = { title: name, style: { left: b.x, top: b.y, width: b.w - 2, height: b.h - 2, background: `color-mix(in srgb, ${p.color} 22%, var(--cds-layer-01))`, borderColor: p.color } };
    const inner = b.w > 48 && b.h > 26 ? <><span>{p.label}</span>{b.h > 44 && <b>{p.said}</b>}</> : null;
    return p.go ? <button type="button" key={i} {...box} aria-label={name} onClick={p.go}>{inner}</button> : <div key={i} {...box}>{inner}</div>;
  })}</div></div>;
}

export type Dial = { label: string; value: number | null; said: string; goal?: number; goalSaid?: string; color?: string; go?: () => void };
/** Half a circle that is full when the target is reached; past it a mark shows where the target was. */
export function Gauges({ dials, title }: { dials: Dial[]; /** of the panel: not said again under the figure */ title?: string }) {
  return <div className="ck-gauges">{dials.map((d, i) => {
    const v = Math.max(0, d.value ?? 0), goal = d.goal && d.goal > 0 ? d.goal : 0, top = Math.max(goal, v) || 1, reached = goal ? Math.round((v / goal) * 100) : null;
    const arc = (a: number, b: number) => { const p = (x: number) => `${60 - 48 * Math.cos(Math.PI * x)},${60 - 48 * Math.sin(Math.PI * x)}`; return `M${p(a)}A48,48 0 0 1 ${p(b)}`; };
    const inner = <>
      <svg viewBox="0 0 120 68" aria-hidden><path d={arc(0, 1)} className="ck-g0" /><path d={arc(0, Math.max(0.004, v / top))} className="ck-g1" style={{ stroke: d.color ?? "var(--series-1)" }} />
        {goal > 0 && v > goal && <line x1={60 - 38 * Math.cos((Math.PI * goal) / top)} y1={60 - 38 * Math.sin((Math.PI * goal) / top)} x2={60 - 58 * Math.cos((Math.PI * goal) / top)} y2={60 - 58 * Math.sin((Math.PI * goal) / top)} className="ck-g2" />}</svg>
      <b>{d.said}</b>{(dials.length > 1 || d.label !== title) && <span>{d.label}</span>}{goal > 0 && <small>{t("Aim")} {d.goalSaid}{reached !== null && `${reached}%` !== d.said && `, ${reached}%`}</small>}</>;
    return d.go ? <button type="button" key={i} onClick={d.go}>{inner}</button> : <div key={i}>{inner}</div>;
  })}</div>;
}

/** Two fields against each other: the darker, the more. The figures stand in the cells. */
export function HeatTable({ data, series, head, xLabel, onPick }: P & { head: string }) {
  const most = Math.max(...data.flatMap((d) => series.map((s) => val(d, s))), 0) || 1;
  return <div className="db-scroll"><table className="tbl db-tbl ck-heat"><thead><tr><th scope="col">{head}</th>{series.map((s) => <th key={s.key} scope="col" className="r">{s.label}</th>)}</tr></thead>
    <tbody>{data.map((d, i) => <tr key={i}><th scope="row">{xLabel(d.x)}</th>{series.map((s, j) => { const v = val(d, s);
      return <td key={s.key} className="r" style={v > 0 ? { background: `color-mix(in srgb, var(--series-2) ${Math.round(6 + (v / most) * 44)}%, var(--cds-layer-01))` } : undefined}>{!v ? <span className="muted">—</span> : onPick ? <button type="button" aria-label={`${xLabel(d.x)}, ${s.label}: ${said(v, s)}`} onClick={() => onPick(i, j)}>{said(v, s)}</button> : said(v, s)}</td>; })}</tr>)}</tbody></table></div>;
}

/** Several figures of the same groups around a centre: a shape per series. Each figure goes to the edge at its own largest value. */
export function Radar({ data, series, xLabel, onPick, alike }: P & { /** the series are parts of one figure: one scale for all */ alike?: boolean }) {
  const [hover, setHover] = useState<number | null>(null);
  const { ref, W, H } = useRoom(240, true);
  const n = data.length, R = Math.max(40, Math.min(W / 2 - 110, H / 2 - 26)), cx = W / 2, cy = H / 2, shown = series.filter((s) => !s.goal);
  const each = (s: Series) => Math.max(...data.map((d) => val(d, s)), s.percent ? 100 : 0) || 1, all = Math.max(...shown.map(each));
  const p = (i: number, r: number) => [cx + r * Math.sin((2 * Math.PI * i) / n), cy - r * Math.cos((2 * Math.PI * i) / n)];
  const at = (d: Row, s: Series) => (R * Math.max(0, val(d, s))) / (alike ? all : each(s));
  return <div className="chart"><Legend series={shown} /><div ref={ref} style={{ position: "relative" }}>
    <svg viewBox={`0 0 ${W} ${H}`} height={H} role={onPick ? "group" : "img"} aria-label={shown.map((s) => s.label).join(", ")} onMouseLeave={() => setHover(null)}>
      {[0.25, 0.5, 0.75, 1].map((k) => <polygon key={k} className="grid" fill="none" points={data.map((_, i) => p(i, R * k).join()).join(" ")} />)}
      {data.map((_, i) => { const [x, y] = p(i, R); return <line key={i} x1={cx} y1={cy} x2={x} y2={y} className="grid" />; })}
      {shown.map((s) => <polygon key={s.key} points={data.map((d, i) => p(i, at(d, s)).join()).join(" ")} fill={s.color} fillOpacity={s.earlier ? 0 : 0.12} stroke={s.color} strokeWidth={2} opacity={s.earlier ? PALE : 1} />)}
      {data.map((d, i) => { const [x, y] = p(i, R + 12), side = Math.abs(x - cx) < 6 ? "middle" : x > cx ? "start" : "end", name = xLabel(d.x);
        return <g key={i} {...picks(i, d, series, xLabel, setHover, onPick)} onMouseEnter={() => setHover(i)}>
          <rect x={side === "middle" ? x - 50 : side === "start" ? x : x - 100} y={y - 10} width={100} height={18} fill="transparent" />
          {shown.map((s) => { const [a, b] = p(i, at(d, s)); return <circle key={s.key} cx={a} cy={b} r={hover === i ? 5 : 3} fill={s.color} opacity={s.earlier ? PALE : 1} onClick={onPick && ((ev) => { ev.stopPropagation(); onPick(i, series.indexOf(s)); })} />; })}
          <text x={x} y={y + 4} textAnchor={side} className="axis">{name.length > 16 ? name.slice(0, 15) + "…" : name}<title>{name}</title></text></g>; })}
    </svg>
    {hover !== null && data[hover] && <div className="tip" style={{ left: "50%" }}><b>{xLabel(data[hover].x)}</b>{shown.map((s) => <div key={s.key}><i style={{ background: s.color, opacity: s.earlier ? PALE : 1 }} />{s.label}<span>{said(val(data[hover], s), s)}</span></div>)}</div>}
  </div></div>;
}

/** How much goes from each group on the left to each one on the right. */
export function Flow({ data, series, xLabel, onPick }: P) {
  const [hv, setHv] = useState<string | null>(null);
  const { ref, W, H } = useRoom(240, true);
  const v = data.map((d) => series.map((s) => Math.max(0, val(d, s)))), left = v.map((r) => r.reduce((a, x) => a + x, 0)), right = series.map((_, j) => v.reduce((a, r) => a + r[j], 0));
  const total = left.reduce((a, x) => a + x, 0) || 1, gap = 10, tall = Math.max(H, Math.max(data.length, series.length) * 26);
  const pad = Math.min(170, W * 0.3), bw = 10;
  // both sides use the scale of the side with more groups, so a band is as thick at both ends
  const k = (tall - gap * (Math.max(data.length, series.length) - 1)) / total;
  const place = (sums: number[]) => { let y = (tall - total * k - gap * (sums.length - 1)) / 2; return sums.map((s) => { const at = { y, h: s * k }; y += s * k + gap; return at; }); };
  const L = place(left), Q = place(right), outL = L.map((x) => x.y), outR = Q.map((x) => x.y), x0 = pad + bw, x1 = W - pad - bw, mid = (x0 + x1) / 2;
  const cut = (x: string) => { const most = Math.max(8, Math.floor(pad / 7.5)); return x.length > most ? x.slice(0, most - 1) + "…" : x; };
  return <div className="chart"><div ref={ref}>
    <svg viewBox={`0 0 ${W} ${tall}`} height={tall} role={onPick ? "group" : "img"} aria-label={data.map((d) => xLabel(d.x)).join(", ")}>
      {data.map((d, i) => series.map((s, j) => { const h = v[i][j] * k; if (!h) return null;
        const a = outL[i], b = outR[j], key = `${i}.${j}`, name = `${xLabel(d.x)} → ${s.label}: ${said(v[i][j], s)}`; outL[i] += h; outR[j] += h;
        return <path key={key} {...press(onPick && (() => onPick(i, j)))} aria-label={name} fill={partColor(i)} opacity={hv === null ? 0.35 : hv === key ? 0.7 : 0.12} onMouseEnter={() => setHv(key)} onMouseLeave={() => setHv(null)} onFocus={() => setHv(key)} onBlur={() => setHv(null)}
          d={`M${x0},${a}C${mid},${a} ${mid},${b} ${x1},${b}L${x1},${b + h}C${mid},${b + h} ${mid},${a + h} ${x0},${a + h}Z`}><title>{name}</title></path>; }))}
      {L.map((p, i) => <g key={i}><rect x={pad} y={p.y} width={bw} height={Math.max(1, p.h)} fill={partColor(i)} /><text x={pad - 6} y={p.y + p.h / 2 + 4} textAnchor="end" className="axis">{cut(xLabel(data[i].x))}<title>{`${xLabel(data[i].x)}: ${said(left[i], series[0])}`}</title></text></g>)}
      {Q.map((p, j) => <g key={j}><rect x={x1} y={p.y} width={bw} height={Math.max(1, p.h)} fill="var(--cds-text-secondary)" /><text x={x1 + bw + 6} y={p.y + p.h / 2 + 4} className="axis">{cut(series[j].label)}<title>{`${series[j].label}: ${said(right[j], series[j])}`}</title></text></g>)}
    </svg></div></div>;
}
