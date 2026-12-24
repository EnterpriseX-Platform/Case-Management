"use client";
// One widget of a dashboard with its numbers. Every bar, cell and figure can
// be pressed to list the cases or work it counted, or to focus the page on it.
import { useEffect, useState } from "react";
import { t } from "@lowcode/core/i18n";
import { asked } from "./query";
import { StackBar } from "./Charts";
import ChartBody, { colOf, formatOf } from "./ChartBody";
import Drill, { CaseTable, DashFilter, Place } from "./Drill";
import GroupTable from "./GroupTable";
import { Result, Rule, TOTAL, Widget } from "./model";
import { limitCss, plainFormat, say, toneCss, write } from "./figures";
import { focusRules, ownSide, Side, switched } from "./reader";
import { beforeWord, colName, groupName } from "./words";

export type { DashFilter, Place } from "./Drill";

/** What the reader may do with a panel besides looking into it. */
export type Reading = { as?: Side; onAs?: (x: Side) => void; focus?: (rules: Rule[]) => void };

export default function WidgetView({ w: built, filter, tick, still, read, beside }: { w: Widget; filter: DashFilter; tick: number; still?: boolean; read?: Reading; /** the figures under the chart as well: an enlarged panel */ beside?: boolean }) {
  const ask = switched(built, read?.as);
  const [got, setGot] = useState<{ res: Result; w: Widget }>(); // a chart changes together with its figures
  const [err, setErr] = useState<string>();
  const [open, setOpen] = useState<{ at: Place; name: string }>();
  const key = JSON.stringify([ask, filter, tick]);
  useEffect(() => {
    let dead = false;
    asked(ask, filter).then((res) => { if (!dead) { setGot({ res, w: ask }); setErr(undefined); } }).catch((x) => !dead && setErr(x.message));
    return () => { dead = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  if (err) return <div className="small late-t">{err}</div>;
  if (!got) return <div className="db-wait" />;
  const { res, w } = got;
  const side = built.switch && ["chart", "pivot"].includes(w.type) && read?.onAs && !still ? <div className="fb-seg db-side2" role="group" aria-label={t("Show")}>{(["count", "sum"] as Side[]).map((x) => {
    const on = (read.as ?? ownSide(built)) === x;
    return <button type="button" key={x} className={on ? "on" : ""} aria-pressed={on} onClick={() => read.onAs!(x)}>{t(x === "count" ? "Count" : "Amount")}</button>; })}</div> : null;
  const skipped = res.skipped?.length ? <div className="small muted">{t("The filter of the page does not apply here")}: {res.skipped.map((x) => `${x.field} (${x.type})`).join(", ")}</div> : null;
  if (!res.rows?.length) return <>{side}<div className="small muted">{t("No data for this period")}</div>{skipped}</>;
  const show = (at: Place, name: string) => { if (!still) setOpen({ at, name }); };
  const rules = open && read?.focus && !open.at.earlier ? focusRules(w, open.at) : [];
  const drill = open && <Drill w={w} filter={filter} at={open.at} name={open.name} focus={rules.length ? () => read!.focus!(rules) : undefined} onClose={() => setOpen(undefined)} />;
  const note = <>{res.note && <div className="small muted">{res.note}</div>}{!!res.more && <div className="small muted">{t("Groups that are not listed")}: {res.more}</div>}{skipped}</>;

  if (w.type === "sla") {
    const color: Record<string, string> = { "On time": "var(--status-good)", "Past goal": "var(--status-warn)", Overdue: "var(--status-bad)", "No SLA": "var(--status-none)" };
    return <><StackBar onPick={still ? undefined : (k) => show({ row: k }, t(k))} parts={res.rows.map((r) => ({ key: String(r[0]), label: t(String(r[0])), value: Number(r[1]) || 0, color: color[String(r[0])] }))} />{skipped}{drill}</>;
  }
  if (w.type === "figures") return <><Figures w={w} res={res} still={still} show={show} />{note}{drill}</>;
  if (w.type === "cases" || w.type === "work") return <><CaseTable res={res} late={w.type === "work"} />{skipped}</>;

  const pick = (i: number, j: number) => {
    const c = colOf(res, j), row = i < 0 ? TOTAL : String(res.rows[i][0]);
    if (c.kind && c.kind !== "prev" && c.kind !== "total") return;
    show({ row, measure: c.measure, ...(w.splitBy && !c.kind ? { col: res.columns[j + 1] } : {}), ...(c.kind === "prev" ? { earlier: true } : {}) }, `${groupName(w.groupBy, row)}, ${colName(w, res, j)}`);
  };
  const table = <GroupTable w={w} res={res} pick={still ? undefined : pick} />;
  if (w.type === "chart" && (w.chart ?? "bars") !== "table" && (w.groupBy || w.chart === "gauge" || w.chart === "donut" || w.chart === "treemap"))
    return <>{side}<ChartBody w={w} res={res} onPick={still ? undefined : pick} />{beside ? <div className="db-scroll db-beside">{table}</div> : w.chart !== "heat" && <div className="sr-only"><GroupTable w={w} res={res} hidden /></div>}{note}{drill}</>;
  return <>{side}<div className="db-scroll">{table}{note}</div>{drill}</>;
}

/** Key figures: each with its target and what it was before. */
function Figures({ w, res, still, show }: { w: Widget; res: Result; still?: boolean; show: (at: Place, name: string) => void }) {
  // the first figure is the one the panel is about: it stands largest
  return <div className={"kf" + (still ? " still" : "") + (res.rows.length > 2 ? " kf-first" : "")}>{res.rows.map((r, i) => {
    const c = res.cols?.[i] ?? { measure: i }, pc = c.format === "percent", f = formatOf(w, c), plain = plainFormat(f), at = { row: String(r[0]), measure: c.measure };
    const cur = Number(r[1]), prev = r.length > 2 && r[2] != null ? Number(r[2]) : NaN, goal = c.goal, x = r[1] == null ? undefined : write(cur, f, pc);
    const delta = r[1] == null || isNaN(prev) || !prev ? null : pc ? cur - prev : Math.round(((cur - prev) / Math.abs(prev)) * 100);
    const reached = goal && goal > 0 ? Math.round((cur / goal) * 100) : null, css = limitCss(x?.color) ?? toneCss(w.measures?.[c.measure]?.tone);
    return (
      <div key={i} className="kf-i">
        <button type="button" tabIndex={still ? -1 : undefined} className={css ? "kf-lim" : undefined} style={css ? { "--lim": css } as React.CSSProperties : undefined} onClick={() => show(at, String(r[0]))}>
          <span>{r[0]}</span><b>{x?.text ?? "—"}{x?.unit && <em>{x.unit}</em>}</b>
          {goal != null && <>{reached !== null && <i className={"kf-g" + (reached >= 100 ? " done" : "")}><u style={{ width: `${Math.max(0, Math.min(100, reached))}%` }} /></i>}<small>{reached !== null && !pc ? <><b>{reached}%</b> {t("of the aim")} {say(goal, plain, pc)}</> : <>{t("Aim")} {say(goal, plain, pc)}</>}</small></>}
        </button>
        {prev === 0 && <span className="kf-was">{beforeWord(w)} {say(0, plain, pc)}</span>}
        {!!prev && <button type="button" className="kf-was" tabIndex={still ? -1 : undefined} onClick={() => show({ ...at, earlier: true }, `${r[0]}, ${beforeWord(w)}`)}>
          {delta !== null && <b>{delta === 0 ? t("Unchanged") : <><svg viewBox="0 0 10 10" width="10" height="10" aria-hidden><path d={delta > 0 ? "M5 1.500 9 8H1z" : "M5 8.500 1 2h8z"} /></svg>{delta > 0 ? "+" : ""}{say(delta)}{pc ? ` ${t("points")}` : "%"}</>}</b>}<span>{beforeWord(w)} {say(prev, plain, pc)}</span></button>}
      </div>
    );
  })}</div>;
}
