"use client";
// One widget of a dashboard with its numbers. Every bar, cell and figure can
// be pressed to list the cases or work it counted.
import { useEffect, useRef, useState } from "react";
import { fiscal, locale, t } from "@/lib/i18n";
import Link from "@/components/TLink";
import { api } from "@/lib/api";
import { GroupedBars, Lines, NamedBars, Series, StackBar } from "@/components/Charts";
import { showDate } from "@/components/DateInput";
import { Err } from "@/components/ui";
import { DATES, Result, Rule, STATUS, timeOf, Widget } from "./model";
import { beforeWord, colName, groupName } from "./words";

const COLORS = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)", "var(--series-5)"];
export type DashFilter = { days: number; from?: string; to?: string; process?: string; where?: Rule[]; /** only for the case it stands beside */ match?: Rule[] };
export type Place = { row: string; col?: string; measure?: number; earlier?: boolean };

const num = (v: number) => v.toLocaleString(locale(), { maximumFractionDigits: 2 });
/** A cell in words: numbers with separators, statuses and dates as people write them. */
function cell(v: unknown, col = ""): string {
  if (v == null || v === "") return "—";
  if (typeof v === "number") return num(v);
  const s = String(v);
  if (/^\d{4}-\d{2}-\d{2}($|T)/.test(s)) return showDate(s);
  if (col === "Budget year") return fiscal(v as number);
  if (col === "Status") return t(STATUS.find((x) => x.value === s)?.label ?? s);
  return s;
}
export default function WidgetView({ w, filter, tick, still }: { w: Widget; filter: DashFilter; tick: number; still?: boolean }) {
  const [res, setRes] = useState<Result | null>(null);
  const [err, setErr] = useState<string>();
  const [open, setOpen] = useState<{ at: Place; name: string }>();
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
  const skipped = res.skipped?.length ? <div className="small muted">{t("The filter of the page does not apply here")}: {res.skipped.map((x) => `${x.field} (${x.type})`).join(", ")}</div> : null;
  if (!res.rows?.length) return <><div className="small muted">{t("No data for this period")}</div>{skipped}</>;
  const show = (at: Place, name: string) => { if (!still) setOpen({ at, name }); };
  const drill = open && <Drill w={w} filter={filter} at={open.at} name={open.name} onClose={() => setOpen(undefined)} />;
  const note = <>{res.note && <div className="small muted">{res.note}</div>}{skipped}</>;

  if (w.type === "sla") {
    const color: Record<string, string> = { "On time": "var(--status-good)", "Past goal": "var(--status-warn)", Overdue: "var(--status-bad)", "No SLA": "var(--status-none)" };
    return <><StackBar onPick={still ? undefined : (k) => show({ row: k }, t(k))} parts={res.rows.map((r) => ({ key: String(r[0]), label: t(String(r[0])), value: Number(r[1]) || 0, color: color[String(r[0])] }))} />{drill}</>;
  }
  if (w.type === "figures") {
    return (
      <><div className={"kf" + (still ? " still" : "")}>{res.rows.map((r, i) => {
        const c = res.cols?.[i] ?? { measure: i }, unit = c.format === "percent" ? "%" : "", at = { row: String(r[0]), measure: c.measure };
        const cur = Number(r[1]), prev = r.length > 2 && r[2] != null ? Number(r[2]) : NaN, goal = c.goal;
        const delta = r[1] == null || isNaN(prev) || !prev ? null : unit ? cur - prev : Math.round(((cur - prev) / Math.abs(prev)) * 100);
        const reached = goal && goal > 0 ? Math.round((cur / goal) * 100) : null;
        return (
          <div key={i} className="kf-i">
            <button type="button" tabIndex={still ? -1 : undefined} onClick={() => show(at, String(r[0]))}>
              <span>{r[0]}</span><b>{r[1] == null ? "—" : cell(r[1]) + unit}</b>
              {goal != null && <>{reached !== null && <i className="kf-g"><u style={{ width: `${Math.max(0, Math.min(100, reached))}%` }} /></i>}<small>{t("Aim")} {num(goal)}{unit}{reached !== null && !unit ? ` · ${reached}%` : ""}</small></>}
            </button>
            {prev === 0 && <span className="kf-was">{beforeWord(w)} 0{unit}</span>}
            {!!prev && <button type="button" className="kf-was" tabIndex={still ? -1 : undefined} onClick={() => show({ ...at, earlier: true }, `${r[0]} · ${beforeWord(w)}`)}>
              {beforeWord(w)} {num(prev)}{unit}{delta !== null && <> · {delta >= 0 ? "+" : ""}{num(delta)}{unit ? ` ${t("points")}` : "%"}</>}</button>}
          </div>
        );
      })}</div>{note}{drill}</>
    );
  }
  if (w.type === "cases" || w.type === "work") return <><CaseTable res={res} late={w.type === "work"} />{skipped}</>;
  const split = !!w.splitBy;
  const col = (j: number) => res.cols?.[j] ?? { measure: j }, name = (j: number) => colName(w, res, j);
  const place = (i: number, j: number): Place => ({ row: String(res.rows[i][0]), measure: col(j).measure, ...(split ? { col: res.columns[j + 1] } : {}), ...(col(j).kind === "prev" ? { earlier: true } : {}) });
  const pick = (i: number, j: number) => { if (col(j).kind !== "goal") show(place(i, j), `${groupName(w.groupBy, String(res.rows[i][0]))} · ${name(j)}`); };
  const time = timeOf(w.groupBy);
  if (w.type === "chart" && (w.chart ?? "bars") !== "table" && w.groupBy) {
    // a figure, the same one earlier and its target have one colour
    const order = split ? [] : Array.from(new Set((res.cols ?? []).map((c) => c.measure)));
    const series: Series[] = res.columns.slice(1).map((_, j) => ({ key: String(j), label: name(j), color: COLORS[(split ? j : Math.max(0, order.indexOf(col(j).measure))) % COLORS.length], earlier: col(j).kind === "prev", goal: col(j).kind === "goal", percent: col(j).format === "percent" }));
    const data = res.rows.map((r) => ({ x: String(r[0]), values: Object.fromEntries(series.map((s, i) => [s.key, Number(r[i + 1]) || 0])) }));
    const xl = (x: string) => { const n = groupName(w.groupBy, x); return n.length > 16 ? n.slice(0, 15) + "…" : n; };
    if (w.chart !== "lines" && !time) return <><NamedBars data={data} series={series} xLabel={(x) => groupName(w.groupBy, x)} onPick={still ? undefined : pick} />{note}{drill}</>;
    const C = w.chart === "lines" ? Lines : GroupedBars;
    return <><C fill data={data} series={series} xLabel={xl} onPick={still ? undefined : pick} />{note}{drill}</>;
  }
  const head = time && !time.date.startsWith("data.") ? t(DATES.find((x) => x.value === time.date)!.label) : "";
  const say = (v: unknown, j: number) => cell(v) + (v != null && col(j).format === "percent" ? "%" : "");
  return (
    <div className="db-scroll"><table className="tbl db-tbl"><thead><tr>{res.columns.map((_, i) => <th key={i} className={i ? "r" : ""}>{i === 0 ? head : name(i - 1)}</th>)}</tr></thead>
      <tbody>{res.rows.map((r, i) => <tr key={i}>{r.map((v, j) => <td key={j} className={j ? "r" : ""}>{!j ? groupName(w.groupBy, String(v)) : v === 0 || v == null || still || col(j - 1).kind === "goal" ? say(v, j - 1) : <button type="button" className="link" onClick={() => pick(i, j - 1)}>{say(v, j - 1)}</button>}</td>)}</tr>)}</tbody></table>
      {note}{drill}</div>
  );
}

function CaseTable({ res, late }: { res: Result; late?: boolean }) {
  const cols = res.columns.filter((c) => c !== "_id");
  const isNum = (j: number) => res.rows.some((r) => typeof r[j] === "number");
  return (
    <div className="db-scroll"><table className="tbl db-tbl"><thead><tr>{cols.map((c, j) => <th key={c} className={isNum(j) ? "r" : ""}>{t(c)}</th>)}</tr></thead>
      <tbody>{res.rows.map((r, i) => <tr key={i} className={late && r[3] ? "late" : ""}>{cols.map((c, j) => <td key={c} className={isNum(j) ? "r" : ""}>{j === 0 ? <Link href={`/cases/${r[r.length - 1]}`}>{String(r[0])}</Link> : cell(r[j], c)}</td>)}</tr>)}</tbody></table>
      {(res.total ?? 0) > res.rows.length && <p className="small muted">{t("Showing")} {num(res.rows.length)} {t("of")} {num(res.total!)}</p>}</div>
  );
}

/** The cases or work behind a number. */
function Drill({ w, filter, at, name, onClose }: { w: Widget; filter: DashFilter; at: Place; name: string; onClose: () => void }) {
  const [res, setRes] = useState<Result>();
  const [err, setErr] = useState<string>();
  const x = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const back = document.activeElement as HTMLElement | null;
    x.current?.focus();
    api.post<Result>("/api/dashboards/query", { widget: w, filter, drill: at }).then(setRes).catch((y) => setErr(y.message));
    const h = (ev: KeyboardEvent) => ev.key === "Escape" && onClose();
    window.addEventListener("keydown", h);
    return () => { window.removeEventListener("keydown", h); back?.focus?.(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const work = !!res?.columns.includes("Step");
  return (
    <div className="modal-bg" onMouseDown={(ev) => { ev.stopPropagation(); if (ev.target === ev.currentTarget) onClose(); }} onClick={(ev) => ev.stopPropagation()}>
      <div className="modal db-drill" role="dialog" aria-modal="true" aria-label={`${w.title}: ${name}`}>
        <div className="modal-head"><div><span className="small muted">{w.title}</span><h3>{name}{res && <span className="muted"> · {num(res.total ?? res.rows.length)} {t(work ? "items" : "cases")}</span>}</h3></div>
          <button ref={x} className="modal-x" aria-label={t("Close")} onClick={onClose}>×</button></div>
        <div className="modal-body"><Err e={err} />{!res && !err && <div className="db-wait" />}{res && (res.rows.length ? <CaseTable res={res} late={work} /> : <p className="muted">{t("No data for this period")}</p>)}</div>
      </div>
    </div>
  );
}
