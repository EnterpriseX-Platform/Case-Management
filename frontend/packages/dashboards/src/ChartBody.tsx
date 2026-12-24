"use client";
// The figures of a chart panel in the kind the builder chose. Bars stand in
// for a kind that does not fit what is counted.
import { GroupedBars, Lines, NamedBars, Series, short } from "./Charts";
import { Areas, BarsAndLine, Boxes, Dial, Donut, Flow, Gauges, HeatTable, Part, partColor, PiledBars, Radar } from "./ChartKinds";
import { drawnAs, lineMeasure } from "./kinds";
import { Col, OTHERS, Result, timeOf, Widget } from "./model";
import { limitCss, plainFormat, say, scaleOf, toneCss, unitOf, write } from "./figures";
import { colName, groupName, headName } from "./words";

export const colOf = (res: Result, j: number): Col => res.cols?.[j] ?? { measure: j };
/** How the figures of a column are written. */
export function formatOf(w: Widget, c: Col) {
  const own = w.measures?.[c.measure]?.format, f = c.money ? { ...own, money: true } : own;
  return c.kind === "share" || c.kind === "change" ? undefined : c.kind && c.kind !== "total" ? plainFormat(f) : f;
}

export default function ChartBody({ w, res, onPick }: { w: Widget; res: Result; onPick?: (i: number, j: number) => void }) {
  const kind = drawnAs(w, res.rows.length), time = !!timeOf(w.groupBy), split = !!w.splitBy;
  const name = (j: number) => colName(w, res, j), label = (x: string) => groupName(w.groupBy, x);
  const said = (j: number) => { const c = colOf(res, j), f = formatOf(w, c); return (v: number) => say(v, f, c.format === "percent"); };
  // a figure, the same one earlier and its target have one colour
  const order = split ? [] : Array.from(new Set((res.cols ?? []).map((c) => c.measure)));
  const series: Series[] = res.columns.slice(1).map((_, j) => {
    const c = colOf(res, j), f = formatOf(w, c), unit = c.format === "percent" ? "" : unitOf(f);
    return { key: String(j), label: unit && !split ? `${name(j)} (${unit})` : name(j), color: (split ? undefined : toneCss(w.measures?.[c.measure]?.tone)) ?? partColor(split ? j : Math.max(0, order.indexOf(c.measure))), earlier: c.kind === "prev", goal: c.kind === "goal", percent: c.format === "percent",
      say: said(j), ...(scaleOf(f) > 1 ? { axis: (v: number) => short(v / scaleOf(f)) } : {}) };
  });
  const data = res.rows.map((r) => ({ x: String(r[0]), values: Object.fromEntries(series.map((s, i) => [s.key, Number(r[i + 1]) || 0])) }));
  const xl = (x: string) => { const n = label(x); return n.length > 16 ? n.slice(0, 15) + "…" : n; };
  const p = { data, series, xLabel: label, onPick }, go = (i: number, j: number) => (onPick ? () => onPick(i, j) : undefined);

  switch (kind) {
    case "stacked": case "full": return <PiledBars {...p} xLabel={time ? xl : label} time={time} whole={kind === "full"} />;
    case "area": return <Areas {...p} xLabel={xl} />;
    case "lines": return <Lines fill {...p} xLabel={xl} />;
    case "combo": return <BarsAndLine {...p} xLabel={xl} line={String((res.cols ?? []).findIndex((c) => !c.kind && c.measure === lineMeasure(res.cols ?? [])))} />;
    case "heat": return <HeatTable {...p} head={headName(w, res)} />;
    case "radar": return <Radar {...p} alike={split} />;
    case "flow": return <Flow {...p} />;
    case "donut": case "treemap": {
      // without groups the figures themselves are the parts
      const parts: Part[] = w.groupBy ? res.rows.map((r, i) => ({ label: label(String(r[0])), value: Number(r[1]) || 0, color: r[0] === OTHERS ? "var(--status-none)" : partColor(i), said: said(0)(Number(r[1]) || 0), go: go(i, 0) }))
        : series.flatMap((s, j) => (s.earlier || s.goal ? [] : [{ label: name(j), value: Number(res.rows[0]?.[j + 1]) || 0, color: s.color, said: said(j)(Number(res.rows[0]?.[j + 1]) || 0), go: go(0, j) }]));
      return kind === "treemap" ? <Boxes parts={parts} /> : <Donut parts={parts} total={said(0)(Math.round(parts.reduce((a, x) => a + x.value, 0) * 100) / 100)} />;
    }
    case "gauge": {
      const dials: Dial[] = res.rows.slice(0, 12).flatMap((r, i) => (res.cols ?? []).flatMap((c, j) => {
        if (c.kind || (w.groupBy && j > 0)) return [];
        const at = (res.cols ?? []).findIndex((g) => g.kind === "goal" && g.measure === c.measure), v = r[j + 1] == null ? null : Number(r[j + 1]), pc = c.format === "percent";
        const goal = at >= 0 && r[at + 1] != null ? Number(r[at + 1]) : pc ? 100 : undefined, x = v === null ? undefined : write(v, formatOf(w, c), pc);
        return [{ label: w.groupBy ? label(String(r[0])) : name(j), value: v, said: v === null ? "—" : said(j)(v), goal, goalSaid: goal === undefined ? undefined : say(goal, plainFormat(formatOf(w, c)), pc), color: limitCss(x?.color), go: v ? go(i, j) : undefined }];
      }));
      return <Gauges dials={dials} title={w.title} />;
    }
  }
  return time ? <GroupedBars fill {...p} xLabel={xl} /> : <NamedBars {...p} />;
}
