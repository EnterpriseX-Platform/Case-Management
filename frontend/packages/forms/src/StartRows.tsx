"use client";
// The rows a table begins with, set in the form builder: filled in like the
// table itself (or pasted from Excel), then which rows have to stay and which
// cells nobody may change.
import { useState } from "react";
import type { Field as F, StartRow } from "@lowcode/core/types";
import { fieldValue } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import { headOf } from "@lowcode/core/numbers";
import { emptyRow, GROUPABLE, Row, START } from "./rows";
import { useOrgNames } from "@lowcode/core/orgs";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import Modal from "@lowcode/ui/Modal";
import TableInput from "./TableInput";

const has = (v: unknown) => v !== undefined && v !== null && v !== "";

export function StartRowsDialog({ f, onSave, onClose }: { f: F; onSave: (rows?: StartRow[]) => void; onClose: () => void }) {
  useOrgNames();
  const cols = (f.columns ?? []).filter((c) => !["table", "file"].includes(c.type) && !c.calc);
  const [rows, setRows] = useState<Row[]>(() => (f.start ?? []).map((r) => ({ ...r.cells, [START]: r.id })));
  const [rules, setRules] = useState<Record<string, { keep?: boolean; lock: string[] }>>(() => Object.fromEntries((f.start ?? []).map((r) => [r.id, { keep: r.keep, lock: r.lock ?? [] }])));
  const [step, setStep] = useState(0);
  // every row gets an id, which stays: running cases know their rows by it
  const put = (xs: Row[]) => {
    const used = new Set([...(f.start ?? []).map((r) => r.id), ...rows.map((r) => r[START])]);
    let n = 0;
    const next = () => { do n++; while (used.has(`r${n}`)); used.add(`r${n}`); return `r${n}`; };
    setRows(xs.map((r) => (r[START] ? r : { ...r, [START]: next() })));
  };
  const rule = (id: string) => rules[id] ?? { lock: [] };
  const lock = (ids: string[], key: string, on: boolean) => setRules((x) => ({ ...x, ...Object.fromEntries(ids.map((id) => { const o = x[id] ?? { lock: [] }; return [id, { ...o, lock: on ? [...new Set([...o.lock, key])] : o.lock.filter((k) => k !== key) }]; })) }));
  const list = rows.filter((r) => !emptyRow({ ...r, [START]: undefined }));
  const save = () => {
    const keys = new Set(cols.map((c) => c.key));
    const out = list.map(({ [START]: id, ...cells }): StartRow => {
      const l = rule(id).lock.filter((k) => keys.has(k));
      return { id, cells: Object.fromEntries(Object.entries(cells).filter(([k, v]) => keys.has(k) && has(v))), ...(rule(id).keep ? { keep: true } : {}), ...(l.length ? { lock: l } : {}) };
    });
    onSave(out.length ? out : undefined); onClose();
  };
  const all = list.map((r) => r[START] as string);
  return <Modal title={`${t("Starting rows")}: ${f.label}`} onClose={onClose} footer={<><button className="btn-o" onClick={onClose}>{t("Cancel")}</button><button className="btn" onClick={save}>{t("Done")}</button></>}>
    <div className="sr-dlg">
      <div className="fb-seg" role="group">{(["1. Fill in the rows", "2. What may be changed"] as const).map((x, i) => <button key={x} type="button" className={step === i ? "on" : ""} aria-pressed={step === i} onClick={() => setStep(i)}>{t(x)}</button>)}</div>
      {step === 0 ? <>
        <p className="small muted">{t("Whoever opens the form finds these rows already there. Leave a cell empty when they should fill it in.")}</p>
        <TableInput f={{ ...f, start: undefined, groupBy: undefined, fixedRows: undefined, columns: cols.map((c) => ({ ...c, readOnly: undefined, required: undefined })) }} v={rows} set={put} a={{ "aria-label": t("Starting rows") }} />
      </> : !list.length ? <p className="muted">{t("There are no rows yet. Fill them in first.")}</p> : <>
        <p className="small muted">{t("Press a cell to lock it: people see its value but cannot change it. A row that must stay cannot be taken out.")}</p>
        <div className="ro-scroll"><table className="tbl sr-lock"><thead><tr>
          <th scope="col">{t("Must stay")}<br /><input type="checkbox" aria-label={t("All rows must stay")} checked={all.every((id) => rule(id).keep)} onChange={(e) => setRules((x) => ({ ...x, ...Object.fromEntries(all.map((id) => [id, { ...rule(id), keep: e.target.checked }])) }))} /></th>
          {cols.map((c) => { const on = all.every((id) => rule(id).lock.includes(c.key)); return <th key={c.key} scope="col">{headOf(c)}<br />{c.readOnly ? <span className="muted">{t("Read-only")}</span> : <button type="button" className="link" onClick={() => lock(all, c.key, !on)}>{t(on ? "Unlock the column" : "Lock the column")}</button>}</th>; })}
        </tr></thead><tbody>{list.map((r, i) => { const id = r[START] as string; return <tr key={id}>
          <td><input type="checkbox" aria-label={`${t("Must stay")}: ${t("row")} ${i + 1}`} checked={!!rule(id).keep} onChange={(e) => setRules((x) => ({ ...x, [id]: { ...rule(id), keep: e.target.checked } }))} /></td>
          {cols.map((c) => { const on = !!c.readOnly || rule(id).lock.includes(c.key), text = has(r[c.key]) ? fieldValue(r[c.key], { ...c, unit: undefined }) : t("(empty)");
            return <td key={c.key}><button type="button" className={"sr-c" + (on ? " on" : "")} disabled={c.readOnly} aria-pressed={on} aria-label={`${t("Locked")}: ${c.label} ${t("row")} ${i + 1}, ${text}`} onClick={() => lock([id], c.key, !on)}>
              <span className={has(r[c.key]) ? "" : "muted"}>{text}</span>{on && <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.500" aria-hidden><path d="M3.500 7.500h9v6h-9zM5.500 7.500V5a2.500 2.500 0 0 1 5 0v2.500" /></svg>}</button></td>; })}
        </tr>; })}</tbody></table></div>
      </>}
    </div>
  </Modal>;
}

/** What the builder sets about the rows of a table. */
export function RowProps({ f, upd, start = true, disabled }: { f: Pick<F, "columns" | "groupBy" | "rowNo" | "start">; upd: (p: Partial<F>) => void; /** the form can give starting rows */ start?: boolean; disabled?: boolean }) {
  const [open, setOpen] = useState(false);
  const cols = (f.columns ?? []).filter((c) => GROUPABLE.includes(c.type));
  return <>
    <Toggle label={t("Number the rows")} disabled={disabled} on={!!f.rowNo} set={(v) => upd({ rowNo: v || undefined })} />
    <div className="fb-prop"><span>{t("Group the rows by")}</span><Dropdown disabled={disabled} options={[{ value: "", label: t("No groups") }, ...cols.map((c) => ({ value: c.key, label: c.label }))]} value={cols.some((c) => c.key === f.groupBy) ? f.groupBy : ""} onChange={(v) => upd({ groupBy: v || undefined })} /></div>
    {!cols.length && <div className="small muted">{t("Rows can be grouped by a column whose values are chosen, such as a dropdown.")}</div>}
    {start && <div className="fb-prop"><span>{t("Starting rows")}{f.start?.length ? `: ${f.start.length}` : ""}</span><button type="button" className="btn-s" onClick={() => setOpen(true)}>{t(f.start?.length ? "Change the starting rows" : "Set starting rows")}</button></div>}
    {open && <StartRowsDialog f={f as F} onSave={(x) => upd({ start: x })} onClose={() => setOpen(false)} />}
  </>;
}
