"use client";
// The parts of a field that every builder edits the same way: its choices
// and, for a table, its columns. Used by the form builder and the case data.
import { useState } from "react";
import { Field as F } from "@/lib/api";
import { t } from "@/lib/i18n";
import { identKey } from "@/lib/keys";
import Dropdown from "@/components/Dropdown";
import { FormulaPicker, formPicks, PickField } from "@/components/Pickers";

type Opt = { value: string; label: string };
const move = <T,>(xs: T[], i: number, d: number) => { const n = xs.slice(); const [x] = n.splice(i, 1); n.splice(Math.max(0, Math.min(n.length, i + d)), 0, x); return n; };

export function Toggle({ label, on, set, disabled }: { label: string; on: boolean; set: (v: boolean) => void; disabled?: boolean }) {
  return <button type="button" className="fb-toggle" role="switch" aria-checked={on} disabled={disabled} onClick={() => set(!on)}><span>{label}</span><i className={on ? "on" : ""} /></button>;
}

/** Smallest and largest value of a number; empty means no limit. */
export function Limits({ min, max, onChange, disabled }: { min?: number; max?: number; onChange: (p: { min?: number; max?: number }) => void; disabled?: boolean }) {
  const num = (x: string) => (x === "" ? undefined : Number(x));
  return <>
    <div className="fb-row2">
      <label className="fb-prop"><span>{t("Smallest value")}</span><input type="number" step="any" value={min ?? ""} disabled={disabled} placeholder={t("No limit")} onChange={(x) => onChange({ min: num(x.target.value), max })} /></label>
      <label className="fb-prop"><span>{t("Largest value")}</span><input type="number" step="any" value={max ?? ""} disabled={disabled} placeholder={t("No limit")} onChange={(x) => onChange({ min, max: num(x.target.value) })} /></label>
    </div>
    {min !== undefined && max !== undefined && min > max && <div className="ferr">{t("The largest value must not be below the smallest")}</div>}
  </>;
}

/** Choices as a list. The stored value is made once from the label and then stays, because saved cases use it. */
export function OptionsEditor({ options, onChange, disabled }: { options: Opt[]; onChange: (o: Opt[]) => void; disabled?: boolean }) {
  const [many, setMany] = useState<string>();
  const set = (i: number, p: Partial<Opt>) => onChange(options.map((o, j) => (j === i ? { ...o, ...p } : o)));
  const fresh = (o: Opt) => /^option\w*$/.test(o.value) || o.value === "";
  const add = (label: string, xs: Opt[]) => [...xs, { value: identKey(label, "option", xs.map((o) => o.value)), label }];
  return (
    <div className="fb-prop"><span>{t("Options")}</span>
      <div className="fb-rows">
        {options.map((o, i) => (
          <div key={i} className="fb-orow">
            <input value={o.label} disabled={disabled} aria-label={`${t("Option")} ${i + 1}`} placeholder={t("Label")} onChange={(x) => set(i, { label: x.target.value })}
              onBlur={() => { if (fresh(o) && /[A-Za-z]/.test(o.label)) set(i, { value: identKey(o.label, "option", options.filter((_, j) => j !== i).map((y) => y.value)) }); }} />
            <input className="mono dev-only-inline" disabled={disabled} value={o.value} placeholder="value" aria-label={t("Stored value")} onChange={(x) => set(i, { value: x.target.value })} />
            <button type="button" className="fb-x" disabled={disabled} aria-label={t("Remove")} onClick={() => onChange(options.filter((_, j) => j !== i))}>×</button>
          </div>
        ))}
        {many !== undefined ? <>
          <textarea autoFocus rows={5} value={many} aria-label={t("One choice per line")} placeholder={t("One choice per line")} onChange={(x) => setMany(x.target.value)} />
          <div className="pk-add"><button type="button" className="btn-s" onClick={() => { onChange(many.split("\n").map((x) => x.trim()).filter(Boolean).reduce((xs, x) => (xs.some((o) => o.label === x) ? xs : add(x, xs)), options)); setMany(undefined); }}>{t("Add")}</button>
            <button type="button" className="link" onClick={() => setMany(undefined)}>{t("Cancel")}</button></div>
        </> : !disabled && <div className="pk-add">
          <button type="button" className="link" onClick={() => onChange(add(`${t("Option")} ${options.length + 1}`, options))}>+ {t("Add option")}</button>
          <button type="button" className="link" onClick={() => setMany("")}>{t("Paste a list")}</button>
        </div>}
      </div>
    </div>
  );
}

const COL_TYPES: [string, string][] = [["text", "Text"], ["textarea", "Long text"], ["number", "Number"], ["money", "Amount"], ["date", "Date"], ["select", "Dropdown"], ["checkbox", "Checkbox"], ["user", "Person"], ["org", "Organisation"]];
const num = (c: F) => c.type === "number" || c.type === "money";

/** The columns of a table: one line each, opened to set the rest. A column can be a table of its own. */
export function ColumnsEditor({ cols, onChange, above = [], depth = 0, disabled }: {
  cols: F[]; onChange: (c: F[]) => void; disabled?: boolean; depth?: number;
  /** What a calculation may use besides the columns of the same row. */
  above?: PickField[];
}) {
  const [open, setOpen] = useState(-1);
  const set = (i: number, p: Partial<F>) => onChange(cols.map((c, j) => (j === i ? { ...c, ...p } : c)));
  const types = [...COL_TYPES.map(([value, l]) => ({ value, label: t(l) })), ...(depth < 1 ? [{ value: "table", label: t("Table in the row") }] : [])];
  const add = () => { const label = `${t("Column")} ${cols.length + 1}`; onChange([...cols, { key: identKey("", "col", cols.map((c) => c.key).concat("col")), label, type: "text" }]); setOpen(cols.length); };
  return (
    <div className="fb-prop"><span>{t("Columns")}</span>
      <div className="fb-rows">
        {cols.map((c, i) => (
          <div key={i} className={"fc" + (open === i ? " on" : "")}>
            <button type="button" className="fc-h" aria-expanded={open === i} onClick={() => setOpen(open === i ? -1 : i)}>
              <span>{c.label || c.key}{c.required ? " *" : ""}</span>
              <small>{types.find((x) => x.value === c.type)?.label ?? c.type}{c.calc ? ` · ${t("Calculated")}` : ""}{c.total ? " · Σ" : ""}</small>
            </button>
            {open === i && <div className="fc-b">
              <div className="fb-prop"><span>{t("Column name")}</span><input value={c.label} disabled={disabled} onChange={(x) => set(i, { label: x.target.value })} /></div>
              <div className="fb-prop dev-only"><span>{t("Variable name")}</span><input className="mono" value={c.key} disabled={disabled} onChange={(x) => set(i, { key: x.target.value.replace(/[^\w]/g, "") })} /></div>
              <div className="fb-prop"><span>{t("Type")}</span><Dropdown options={types} value={c.type} disabled={disabled}
                onChange={(v) => set(i, { type: v || "text", calc: undefined, total: undefined, ...(v === "number" || v === "money" ? {} : { min: undefined, max: undefined }), ...(v === "table" && !c.columns?.length ? { columns: [{ key: "item", label: t("Item"), type: "text" }] } : {}), ...(v === "select" && !c.options?.length ? { options: [{ value: "option", label: t("Option A") }] } : {}) })} /></div>
              {c.type === "select" && <OptionsEditor options={c.options ?? []} disabled={disabled} onChange={(o) => set(i, { options: o })} />}
              {c.type === "table" && <ColumnsEditor cols={c.columns ?? []} depth={depth + 1} disabled={disabled} above={[...formPicks(cols.filter((_, j) => j !== i)), ...above]} onChange={(x) => set(i, { columns: x })} />}
              {num(c) && <>
                <div className="fb-prop"><span>{t("Calculated from")}</span>
                  <FormulaPicker expr={c.calc} disabled={disabled} fields={[...formPicks(cols.filter((_, j) => j !== i)), ...above]} onChange={(x) => set(i, { calc: x, ...(x ? { required: undefined, min: undefined, max: undefined } : {}) })} /></div>
                {!c.calc && <Limits min={c.min} max={c.max} disabled={disabled} onChange={(p) => set(i, p)} />}
                <Toggle label={t("Show the total under the table")} disabled={disabled} on={!!c.total} set={(v) => set(i, { total: v || undefined })} />
              </>}
              {!c.calc && <><Toggle label={t("Required")} disabled={disabled} on={!!c.required} set={(v) => set(i, { required: v || undefined })} />
                <Toggle label={t("Read-only")} disabled={disabled} on={!!c.readOnly} set={(v) => set(i, { readOnly: v || undefined })} /></>}
              {!disabled && <div className="pk-add">
                <button type="button" className="link" disabled={i === 0} onClick={() => { onChange(move(cols, i, -1)); setOpen(i - 1); }}>{t("Move left")}</button>
                <button type="button" className="link" disabled={i === cols.length - 1} onClick={() => { onChange(move(cols, i, 1)); setOpen(i + 1); }}>{t("Move right")}</button>
                <button type="button" className="link danger" onClick={() => { onChange(cols.filter((_, j) => j !== i)); setOpen(-1); }}>{t("Remove")}</button>
              </div>}
            </div>}
          </div>
        ))}
        {!disabled && <button type="button" className="link" onClick={add}>+ {t("Add column")}</button>}
      </div>
    </div>
  );
}
