"use client";
// Points to correct. Whoever sends work back marks questions or rows and says
// what is wrong; the one who corrects ticks them off; the one who asked sees
// the answer of then and of now.
import { createContext, useContext, useRef, useState } from "react";
import type { BackStep } from "@lowcode/core/types";
import { tickOf } from "./sources";
import { fieldValue } from "@lowcode/core/format";
import { Change, Mark, Point, rowName, toggleMark } from "./differences";
import { t } from "@lowcode/core/i18n";
import { useOutside } from "@lowcode/core/outside";
import Dropdown from "@lowcode/ui/Dropdown";

type Asking = { can: (field: string) => boolean; marked: (field: string, row?: number) => boolean; toggle: (field: string, row?: number) => void };
export const Ask = createContext<Asking | null>(null);
/** The context of a form while its reader writes what must be changed. */
export const asking = (to: BackStep | undefined, marks: Mark[], set: (m: Mark[]) => void): Asking | null => (!to?.fields?.length ? null : {
  can: (k) => to.fields!.some((f) => f.key === k), marked: (k, r) => marks.some((m) => m.field === k && m.row === r), toggle: (k, r) => set(toggleMark(marks, k, r)),
});

/** The button beside a question, there only while work is being sent back. */
export function AskChange({ field, row, label }: { field: string; row?: number; label: string }) {
  const a = useContext(Ask);
  if (!a?.can(field)) return null;
  const on = a.marked(field, row);
  return <button type="button" className={"fl-ask" + (on ? " on" : "")} aria-pressed={on} aria-label={`${t("Ask for a change")}: ${label}`} onClick={() => a.toggle(field, row)}>{on ? `✓ ${t("Marked")}` : t("Ask for a change")}</button>;
}
/** Whether rows of this table can be marked now. */
export const useAsking = (field?: string) => { const a = useContext(Ask); return !!field && !!a?.can(field); };

/** What must be changed, to which step it goes, and the points. */
export function SendBack({ back, to, setTo, why, setWhy, marks, setMarks, reasons, vars, group, busy, onCancel, onSend }: {
  back: BackStep[]; to?: string; setTo: (x: string) => void; why: string; setWhy: (x: string) => void; marks: Mark[]; setMarks: (m: Mark[]) => void;
  reasons?: string[]; vars: Record<string, any>; group: boolean; busy: boolean; onCancel: () => void; onSend: () => void;
}) {
  const fields = back.find((b) => b.node === to)?.fields ?? [];
  const def = (k: string) => fields.find((f) => f.key === k);
  const rows = (k: string): Record<string, unknown>[] => (def(k)?.columns?.length && Array.isArray(vars[k]) ? vars[k] : []);
  const rowOpts = (k: string) => [{ value: "", label: t("The whole table") }, ...rows(k).map((r, i) => ({ value: String(i), label: `${t("Row")} ${i + 1}${rowName(def(k)?.columns, r) ? `, ${rowName(def(k)?.columns, r)}` : ""}` }))];
  const put = (i: number, p: Partial<Mark>) => setMarks(marks.map((m, j) => (j === i ? { ...m, ...p } : m)));
  const box = useRef<HTMLDivElement>(null);
  const typed = (el: HTMLTextAreaElement) => el.setCustomValidity("");
  // what is still empty is pointed at when one presses the button: a grey button would not say what it waits for
  const send = () => {
    const must = [...(box.current?.querySelectorAll<HTMLTextAreaElement>("textarea[data-must]") ?? [])], empty = must.find((x) => !x.value.trim());
    must.forEach(typed);
    if (!empty) return onSend();
    empty.setCustomValidity(t("Write what must be changed")); empty.reportValidity();
  };
  return (
    <div className="tf-ask fl-back" ref={box} role="group" aria-label={t("Send back")}>
      {back.length > 1 ? <><div className="lbl">{t("Send to")}</div><Dropdown options={back.map((b) => ({ value: b.node, label: b.who ? `${b.name} (${b.who})` : b.name }))} value={to} onChange={setTo} /></>
        : <p className="small muted">{t("Send to")} {back[0]?.name}{back[0]?.who ? ` (${back[0].who})` : ""}</p>}
      {fields.length > 0 && <>
        <div className="lbl">{t("Points to correct")}{marks.length > 0 && ` (${marks.length})`}</div>
        {!marks.length && <p className="small muted">{t("Press “Ask for a change” beside a question of the form, or choose one here.")}</p>}
        <ul className="fl-marks">{marks.map((m, i) => (
          <li key={`${m.field}:${m.row ?? ""}`}>
            <div className="fl-mark-h"><b>{def(m.field)?.label ?? m.field}</b>
              <button type="button" className="pk-x" aria-label={`${t("Remove")} ${def(m.field)?.label ?? ""}`} onClick={() => setMarks(marks.filter((_, j) => j !== i))}>×</button></div>
            {rows(m.field).length > 0 && <Dropdown a={{ "aria-label": t("Row") }} options={rowOpts(m.field).filter((o) => o.value === String(m.row ?? "") || !marks.some((x) => x.field === m.field && String(x.row ?? "") === o.value))} value={String(m.row ?? "")} onChange={(x: string) => put(i, { row: x ? Number(x) : undefined })} placeholder={t("The whole table")} />}
            <textarea rows={2} autoFocus={!m.note} aria-label={`${t("What must be changed")}: ${def(m.field)?.label ?? ""}`} placeholder={t("What must be changed")} value={m.note} data-must onChange={(x) => { typed(x.target); put(i, { note: x.target.value }); }} />
          </li>
        ))}</ul>
        <Dropdown a={{ "aria-label": t("Choose a question to mark") }} options={fields.filter((f) => rows(f.key).length || !marks.some((m) => m.field === f.key)).map((f) => ({ value: f.key, label: f.label }))} value={undefined} placeholder={t("Choose a question to mark")}
          onChange={(k: string) => { if (!k) return; const used = marks.filter((m) => m.field === k).map((m) => m.row); if (!used.includes(undefined)) return setMarks([...marks, { field: k, note: "" }]); const free = rows(k).findIndex((_, i) => !used.includes(i)); if (free >= 0) setMarks([...marks, { field: k, row: free, note: "" }]); }} />
      </>}
      <label className="lbl" htmlFor="tf-why">{t(marks.length ? "Message to them (not required)" : "What must be changed")}</label>
      {!!reasons?.length && <div className="chips-b fl-reasons">{reasons.map((r) => <button key={r} type="button" className="chip-b" onClick={() => setWhy(why.trim() ? `${why.trim()}\n${r}` : r)}>{r}</button>)}</div>}
      <textarea id="tf-why" rows={3} autoFocus={!marks.length} data-must={marks.length ? undefined : true} value={why} onChange={(x) => { typed(x.target); setWhy(x.target.value); }} />
      <p className="small muted">{t(group ? "When the change is made, everyone in the group is asked again." : "It comes back to you when the change is made.")}</p>
      <div className="tf-row"><span className="tf-state" /><button type="button" className="btn-o" onClick={onCancel}>{t("Cancel")}</button>
        <button type="button" className="btn" disabled={busy || !to} onClick={send}>{t("Send back")}</button></div>
    </div>
  );
}

/** For who corrects: what to change, each with a way to it and a tick. */
export function ToCorrect({ work, points, onShow, onChange }: { work: string; points: Point[]; onShow: (field: string, row?: number) => void; onChange: (p: Point[]) => void }) {
  const [e, setE] = useState<string>();
  const outside = useOutside();
  const tick = (p: Point, done: boolean) => {
    onChange(points.map((x) => (x.id === p.id ? { ...x, done } : x)));
    (outside ? outside.tick?.(p.id, done) ?? Promise.resolve() : tickOf()?.(work, p.id, done) ?? Promise.resolve()).then(() => setE(undefined)).catch((x: Error) => { setE(x.message); onChange(points); });
  };
  const n = points.filter((p) => p.done).length;
  return (
    <section className="fl-pts" aria-label={t("Points to correct")}>
      <h3>{t("Points to correct")} <span className="small muted" aria-live="polite">{n}/{points.length} {t("dealt with")}</span></h3>
      {e && <div className="err" role="alert">{e}</div>}
      <ul>{points.map((p) => (
        <li key={p.id} className={p.done ? "done" : ""}>
          <div><button type="button" className="link" onClick={() => onShow(p.field, p.row)}>{p.label}{p.row ? `, ${t("row")} ${p.row}` : ""}</button><p>{p.note}</p></div>
          <label className="chk"><input type="checkbox" checked={!!p.done} onChange={(x) => tick(p, x.target.checked)} /><span>{t("Dealt with")}</span></label>
        </li>
      ))}</ul>
    </section>
  );
}

const side = (c: Change | undefined, k: "was" | "now") => (!c ? null : c.rows ? c.rows.map((r, i) => <div key={i}>{c.rows!.length > 1 && <span className="small muted">{t("row")} {r.no} </span>}{r.cells.map((x) => `${x.field.label}: ${x[k] === undefined ? "—" : fieldValue(x[k], x.field as any)}`).join(", ")}</div>)
  : c[k] === undefined ? "—" : fieldValue(c[k], c.field as any));

/** For who asked: each point with the answer before and after. */
export function Corrected({ points }: { points: Point[] }) {
  return (
    <section className="fl-pts" aria-label={t("What was corrected")}>
      <h3>{t("What was corrected")}</h3>
      <div className="ro-scroll"><table className="tbl fl-cmp">
        <thead><tr><th scope="col">{t("You asked")}</th><th scope="col">{t("Before")}</th><th scope="col">{t("After")}</th></tr></thead>
        <tbody>{points.map((p) => (
          <tr key={p.id}>
            <th scope="row">{p.label}{p.row ? `, ${t("row")} ${p.row}` : ""}<span className="small">{p.note}</span></th>
            {p.same || p.gone ? <td colSpan={2}><span className={"tag fl-tag" + (p.same ? " fl-warn" : "")}>{t(p.gone ? "The row was taken out" : "Nothing was changed")}</span>{p.done && <span className="small muted"> {t("marked as dealt with")}</span>}</td>
              : <><td data-label={t("Before")}>{side(p.change, "was")}</td><td data-label={t("After")}>{side(p.change, "now")}{!p.done && <span className="small muted">{t("not marked as dealt with")}</span>}</td></>}
          </tr>
        ))}</tbody>
      </table></div>
    </section>
  );
}

