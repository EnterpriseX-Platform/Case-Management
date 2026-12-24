"use client";
// Building a dashboard: new panels, moving and sizing them on the grid, and
// the side where one is set up. Used by the whole <Dashboard> and by pages
// that put more around it.
import { useEffect, useRef, useState } from "react";
import { t } from "@lowcode/core/i18n";
import { RichEdit } from "@lowcode/ui/RichText";
import type { Subject } from "@lowcode/ui/RuleList";
import { arrange } from "./arrange";
import { clamp, compact, ROW_H } from "./grid";
import { type Dash, type Pos, type Widget, WIDGET_TYPES } from "./model";
import { textSlots } from "./TextPanel";
import WidgetEditor from "./WidgetEditor";

const newId = () => "p" + Math.random().toString(36).slice(2, 10);
const PLACE: Pos = { x: 0, y: 0, w: 12, h: 8 };
const bottom = (ws: Widget[]) => ws.reduce((m, w) => Math.max(m, (w.pos?.y ?? 0) + (w.pos?.h ?? 0)), 0);

/** A panel of a kind with what it shows first, below the others; "row" is a heading over the panels under it. */
export function newPanel(type: string, ws: Widget[], more?: Partial<Widget>): Widget {
  const count = [{ label: t("Cases"), agg: "count" }], row = type === "row";
  return {
    id: newId(), type: row ? "text" : type, w: type === "chart" ? 8 : 6, title: t(row ? "Section heading" : WIDGET_TYPES.find((x) => x.value === type)?.label ?? "Panel"),
    ...(type === "chart" ? { groupBy: "created.week", chart: "bars", measures: count } : type === "figures" ? { measures: count } : type === "pivot" ? { groupBy: "stage", splitBy: "processKey", measures: count }
      : type === "work" || type === "cases" ? { limit: 10 } : type === "text" ? { text: "" } : row ? { row: true } : {}),
    pos: { x: 0, y: bottom(ws), w: row ? 24 : 12, h: row ? 1 : 8 }, ...more,
  };
}
export const copyPanel = (w: Widget, ws: Widget[]): Widget => ({ ...structuredClone(w), id: newId(), pos: { ...(w.pos ?? PLACE), y: bottom(ws) } });

/** Moving and sizing by hand. show draws the page on its way, drop is the end of it: one step, from `was`. */
export function useGridDrag(d: Dash | null, show: (f: (x: Dash | null) => Dash | null) => void, drop: (was: Dash, f: (x: Dash | null) => Dash | null) => void) {
  const grid = useRef<HTMLDivElement>(null);
  const [drag, setDrag] = useState<{ i: number; mode: "move" | "size"; x0: number; y0: number; pos: Pos; was: Dash } | null>(null);
  useEffect(() => {
    if (!drag || !d) return;
    let moved = false; // a press on the heading only chooses the panel
    const mv = (ev: PointerEvent) => {
      const g = grid.current!.getBoundingClientRect(), { pos } = drag;
      const dx = Math.round((ev.clientX - drag.x0) / ((g.width + 8) / 24)), dy = Math.round((ev.clientY - drag.y0) / (ROW_H + 8));
      const p = drag.mode === "move" ? { ...pos, x: clamp(pos.x + dx, 0, 24 - pos.w), y: Math.max(0, pos.y + dy) } : { ...pos, w: clamp(pos.w + dx, 2, 24 - pos.x), h: Math.max(2, pos.h + dy) };
      moved = moved || dx !== 0 || dy !== 0;
      if (moved) show((cur) => cur && { ...cur, widgets: cur.widgets.map((w, j) => (j === drag.i ? { ...w, pos: p } : w)) });
    };
    const up = () => { if (moved) drop(drag.was, (cur) => cur && { ...cur, widgets: compact(cur.widgets, drag.i) }); setDrag(null); };
    window.addEventListener("pointermove", mv); window.addEventListener("pointerup", up);
    return () => { window.removeEventListener("pointermove", mv); window.removeEventListener("pointerup", up); };
  }, [drag]); // eslint-disable-line react-hooks/exhaustive-deps
  const grab = (i: number, mode: "move" | "size", pos: Pos) => (ev: React.PointerEvent) => { if (!d) return; ev.preventDefault(); ev.stopPropagation(); setDrag({ i, mode, x0: ev.clientX, y0: ev.clientY, pos, was: d }); };
  return { grid, grab };
}

type SideProps = { d: Dash; sel: number; onSel: (i: number) => void; subjects: Subject[]; /** whole: a step of its own to undo */ onChange: (p: Partial<Dash>, whole?: boolean) => void;
  /** more kinds of panels than these, each with its own way to be made and set up */ more?: { label: string; add: () => void }[]; children?: React.ReactNode };
/** What is beside the grid while building: the panels to add, or the one chosen. children: settings of a kind of its own. */
export function PanelSide({ d, sel, onSel, subjects, onChange, more, children }: SideProps) {
  const cur = d.widgets[sel];
  const upd = (p: Partial<Widget>) => onChange({ widgets: d.widgets.map((w, j) => (j === sel ? { ...w, ...p } : w)) });
  const add = (type: string) => { onChange({ widgets: [...d.widgets, newPanel(type, d.widgets)] }, true); onSel(d.widgets.length); };
  if (!cur) return <><h3>{t("Add")}</h3>
    <div className="fb-pal">
      {WIDGET_TYPES.map((x) => <button key={x.value} onClick={() => add(x.value)}>{t(x.label)}</button>)}
      <button onClick={() => add("row")}>{t("Section heading")}</button>
      {more?.map((x) => <button key={x.label} onClick={x.add}>{x.label}</button>)}
    </div>
    {d.widgets.length > 1 && <div className="db-arr"><button type="button" className="btn-o" onClick={() => onChange({ widgets: arrange(d.widgets) }, true)}>{t("Arrange the panels")}</button>
      <p className="small muted">{t("Figures on top, the course of time wide, parts of the whole beside it, lists at the end. You can undo it.")}</p></div>}</>;
  const known = WIDGET_TYPES.some((x) => x.value === cur.type);
  return (
    <div className="db-props">
      <button type="button" className="link small" onClick={() => onSel(-1)}>← {t("Add another panel")}</button>
      <div className="fb-selbar"><b>{t(WIDGET_TYPES.find((x) => x.value === cur.type)?.label ?? "Panel")}</b><span className="fb-sp" />
        <button className="btn-s" onClick={() => onChange({ widgets: [...d.widgets, copyPanel(cur, d.widgets)] }, true)}>{t("Duplicate")}</button>
        <button className="btn-s danger" onClick={() => { onChange({ widgets: compact(d.widgets.filter((_, j) => j !== sel)) }, true); onSel(-1); }}>{t("Remove")}</button></div>
      <label className="fb-prop"><span>{t("Title")}</span><input value={cur.title} onChange={(x) => upd({ title: x.target.value })} /></label>
      <label className="fb-prop"><span>{t("Title")} ({t("English")})</span><input value={cur.titleEn ?? ""} onChange={(x) => upd({ titleEn: x.target.value || undefined })} /></label>
      {children}
      {cur.type === "text" && !cur.row && <div className="fb-prop"><span>{t("Text")}</span><RichEdit rows={10} label={t("Text")} value={cur.text ?? ""} slots={textSlots(d.widgets)} onChange={(text) => upd({ text })} /></div>}
      {cur.type === "text" && !cur.row && <div className="fb-prop"><span>{t("Text")} ({t("English")})</span><RichEdit rows={6} label={`${t("Text")} (${t("English")})`} value={cur.textEn ?? ""} slots={textSlots(d.widgets)} onChange={(x) => upd({ textEn: x || undefined })} /></div>}
      {!cur.row && cur.type !== "text" && known && <WidgetEditor key={cur.id ?? sel} w={cur} subjects={subjects} onChange={upd} />}
    </div>
  );
}
