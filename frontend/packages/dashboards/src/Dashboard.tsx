"use client";
// A whole dashboard for any application: look at it, filter it, enlarge and
// present it, and build it when onSave is given. Figures come from
// configure({ "dashboards:query": … }).
import { useMemo, useState } from "react";
import { t } from "@lowcode/core/i18n";
import { said } from "@lowcode/core/said";
import { useBuilder } from "@lowcode/core/useBuilder";
import { Err } from "@lowcode/ui/basic";
import Dropdown from "@lowcode/ui/Dropdown";
import { dashFields, RuleList, ruleWords, type Subject } from "@lowcode/ui/RuleList";
import { useDialog } from "@lowcode/ui/useDialog";
import { layout, ROW_H } from "./grid";
import Help from "./Help";
import type { Dash, Widget } from "./model";
import { PanelSide, useGridDrag } from "./panels";
import Present from "./Present";
import { firstChoices, focusOn, type Reader } from "./reader";
import { chipWords, FilterSettings, ReaderChips, ReaderFilters } from "./ReaderBar";
import TextPanel from "./TextPanel";
import WidgetView from "./WidgetView";
import { inWords, periodName, periodNote } from "./words";

const PERIODS: [number, string][] = [[7, "Last 7 days"], [30, "Last 30 days"], [90, "Last 90 days"], [365, "Last 12 months"]];
export type DashboardProps = {
  value: Dash;
  /** What can be counted, with its stages and fields; needed to filter and to build. */
  subjects?: Subject[];
  /** Keeps the dashboard and answers with what is kept; without it nobody can change it here. */
  onSave?: (d: Dash) => Promise<Dash | void>;
  /** Counts up when the figures should be asked for again. */
  tick?: number;
};

export default function Dashboard({ value, subjects = [], onSave, tick = 0 }: DashboardProps) {
  const dlg = useDialog();
  const start = useMemo(() => ({ ...value, widgets: layout(value.widgets) }), [value]);
  const [edit, setEdit] = useState(false), [sel, setSel] = useState(-1), [e, setE] = useState<string>();
  const [days, setDays] = useState(value.days || 30);
  const [reader, setReader] = useState<Reader>({ where: firstChoices(value), as: {} });
  const [large, setLarge] = useState<{ at: number; all: boolean }>();
  const h = useBuilder<Dash>(start, { on: edit, ask: () => dlg.confirm(t("Leave without saving?"), { ok: t("Leave"), danger: true, body: t("What you changed here is lost.") }) });
  const d = useMemo(() => (edit ? h.now : inWords(h.now)), [h.now, edit]), upd = (p: Partial<Dash>, whole?: boolean) => h.change({ ...h.now, ...p }, whole);
  const { grid, grab } = useGridDrag(d, (f) => h.show((x) => f(x) ?? x), (was, f) => h.drop(was, (x) => f(x) ?? x));

  const to = new Date(), from = new Date(+to - days * 864e5);
  const where = edit ? firstChoices(d) : reader.where, fields = dashFields(subjects, d.process, false);
  const filter = { days, process: d.process, where: [...(d.where ?? []), ...where] };
  const words = { period: periodName(from, to), caseType: subjects.find((x) => x.key === d.process)?.name ?? t("All"), filters: [...(d.where ?? []).map((x) => ruleWords(x, fields)), ...where.map((x) => chipWords(x, fields, d.filters))].join(", ") || t("All") };
  const show = (w: Widget, beside?: boolean) => w.type === "text" ? <TextPanel text={w.text} widgets={d.widgets} filter={filter} tick={tick} words={words} />
    : <WidgetView w={w} filter={filter} tick={tick} still={edit} beside={beside} read={{ as: w.id ? reader.as[w.id] : undefined, onAs: w.id ? (x) => setReader({ ...reader, as: { ...reader.as, [w.id!]: x } }) : undefined,
      focus: (rules) => { setLarge(undefined); setReader({ ...reader, where: focusOn(reader.where, rules) }); } }} />;
  const slides = d.widgets.filter((w) => !w.row).map((w, i) => ({ key: w.id ?? String(i), title: w.title, help: w.help, body: show(w, true) }));
  const save = () => { const sent = { ...d, days }; onSave!(sent).then((x) => { h.settle({ ...sent, ...x, widgets: layout((x ?? sent).widgets) }); setE(undefined); }, (x) => setE(said(x))); };

  return (
    <div className={"db" + (edit ? " db-edit" : "")}>
      {dlg.node}
      {large && <Present slides={large.all ? slides : slides.slice(large.at, large.at + 1)} screen={large.all} about={`${d.name}, ${words.period}`} onClose={() => setLarge(undefined)} />}
      <div className="db-head">
        <div className="db-titles">{edit ? <input className="fb-name" value={d.name} onChange={(x) => upd({ name: x.target.value })} aria-label={t("Dashboard name")} /> : <h1>{d.name}</h1>}</div>
        <span className="fb-sp" />
        {onSave && <div className="fb-seg"><button type="button" aria-pressed={!edit} className={edit ? "" : "on"} onClick={() => { setEdit(false); setSel(-1); }}>{t("View")}</button><button type="button" aria-pressed={edit} className={edit ? "on" : ""} onClick={() => setEdit(true)}>{t("Edit")}</button></div>}
        {edit ? <>
          <button type="button" className="btn-s" disabled={!h.canUndo} onClick={() => { h.undo(); setSel(-1); }}>{t("Undo")}</button><button type="button" className="btn-s" disabled={!h.canRedo} onClick={() => { h.redo(); setSel(-1); }}>{t("Redo")}</button>
          <button type="button" className="btn" disabled={!h.dirty} onClick={save}>{t("Save")}</button>
        </> : slides.length > 0 && <button type="button" className="btn-s" onClick={() => setLarge({ at: 0, all: true })}>{t("Present")}</button>}
      </div>
      <Err e={e} />
      <div className="db-filters">
        <Dropdown aria-label={t("Period")} options={[...PERIODS.map(([n, l]) => ({ value: String(n), label: t(l) })), ...(PERIODS.some(([n]) => n === days) ? [] : [{ value: String(days), label: `${days} ${t("days")}` }])]} value={String(days)} onChange={(v: string) => { setDays(Number(v)); if (edit) h.touch(); }} />
        {edit ? <RuleList rules={d.where} fields={fields} add={t("Filter for the whole page")} onChange={(x) => upd({ where: x })} /> : <ReaderFilters d={d} fields={fields} where={reader.where} onChange={(x) => setReader({ ...reader, where: x })} />}
      </div>
      {!edit && <ReaderChips d={d} fields={fields} where={reader.where} onChange={(x) => setReader({ ...reader, where: x })} />}
      <div className="db-body">
        <div className="db-grid" ref={grid} style={{ gridAutoRows: edit ? ROW_H : `minmax(${ROW_H}px, auto)` }}>
          {d.widgets.map((w, i) => {
            const pos = w.pos!, on = () => edit && setSel(i);
            if (w.row) return <div key={w.id ?? i} className={"db-row" + (sel === i ? " sel" : "")} style={{ gridColumn: "1 / -1", gridRow: `${pos.y + 1} / span 1` }} onClick={on}><b className="db-rowt">{w.title}</b>{edit && <span className="db-handle" onPointerDown={grab(i, "move", pos)}>⠿</span>}</div>;
            return (
              <section key={w.id ?? i} className={"db-w" + (sel === i ? " sel" : "")} style={{ gridColumn: `${pos.x + 1} / span ${pos.w}`, gridRow: `${pos.y + 1} / span ${pos.h}` }} onClick={on}>
                <h4 className={edit ? "db-drag" : ""} onPointerDown={(ev) => { if (edit && !(ev.target as HTMLElement).closest("button")) grab(i, "move", pos)(ev); }}>
                  <span>{w.title}{periodNote(w) && <small className="db-any"> {periodNote(w)}</small>}</span>{w.help && <Help title={w.title} text={w.help} />}
                  {!edit && <button type="button" className="btn-s db-pedit db-noprint" aria-label={`${t("Enlarge")}: ${w.title}`} onClick={() => setLarge({ at: slides.findIndex((x) => x.key === (w.id ?? String(i))), all: false })}>{t("Enlarge")}</button>}
                </h4>
                <div className="db-wbody" data-room>{show(w)}</div>
                {edit && <span className="db-rs" onPointerDown={grab(i, "size", pos)} />}
              </section>
            );
          })}
          {!d.widgets.length && <div className="wq-empty" style={{ gridColumn: "1 / -1" }}>{t(edit ? "Add a panel from the side." : "This dashboard has no panels yet.")}</div>}
        </div>
        {edit && <aside className="db-side"><PanelSide d={d} sel={sel} onSel={setSel} subjects={subjects} onChange={upd} />
          {!d.widgets[sel] && <div className="db-props"><FilterSettings filters={d.filters} fields={fields} onChange={(filters) => upd({ filters })} /></div>}</aside>}
      </div>
    </div>
  );
}
