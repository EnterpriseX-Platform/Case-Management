"use client";
// The parts of a field that every builder edits the same way: its choices
// and, for a table, its columns. Used by the form builder and the case data.
import { useState } from "react";
import type { Field as F } from "@lowcode/core/types";
import { t } from "@lowcode/core/i18n";
import { Toggle } from "@lowcode/ui/Toggle";
import { FILE_KINDS } from "./filekinds";
import { identKey } from "@lowcode/core/keys";
import ChoiceSource from "./ChoiceSource";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import { TonePick } from "@lowcode/ui/Tone";
import { useFileLimits } from "./Files";
import { FormFilePick } from "./FormNote";
import { DatePicker, DECIMALS, FormulaPicker, formPicks, PickField } from "@lowcode/ui/Pickers";

type Opt = { value: string; label: string; color?: string; sample?: boolean };
const move = <T,>(xs: T[], i: number, d: number) => { const n = xs.slice(); const [x] = n.splice(i, 1); n.splice(Math.max(0, Math.min(n.length, i + d)), 0, x); return n; };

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

/** The earliest and the latest day of a date: today, a day, or another date of the form. */
export function DayLimits({ f, dates, onChange, disabled }: { f: Pick<F, "notBefore" | "notAfter">; dates: F[]; onChange: (p: Partial<F>) => void; disabled?: boolean }) {
  const [fixed, setFixed] = useState<string[]>([]);
  return <>{([["notBefore", "Not before"], ["notAfter", "Not after"]] as const).map(([k, name]) => {
    const v = f[k], day = !!v && v !== "today" && !v.startsWith("="), open = day || (!v && fixed.includes(k));
    return <div key={k} className="fb-prop"><span>{t(name)}</span>
      <Dropdown disabled={disabled} value={open ? "day" : v ?? ""} onChange={(x) => { setFixed(x === "day" ? [...fixed, k] : fixed.filter((y) => y !== k)); onChange({ [k]: x && x !== "day" ? x : undefined }); }}
        options={[{ value: "", label: t("No limit") }, { value: "today", label: t("The day it is filled in") }, { value: "day", label: t("A fixed day") }, ...dates.filter((d, i) => dates.findIndex((y) => y.key === d.key) === i).map((d) => ({ value: `=${d.key}`, label: d.label || d.key, hint: t("another date") }))]} />
      {open && <DateInput disabled={disabled} value={day ? v : ""} label={t(name)} onChange={(x) => onChange({ [k]: x || undefined })} />}
    </div>;
  })}</>;
}

/** How a number is written: its decimals and what it counts. */
export function NumberLook({ f, onChange, disabled }: { f: { decimals?: number; unit?: string }; onChange: (p: { decimals?: number; unit?: string }) => void; disabled?: boolean }) {
  return <div className="fb-row2">
    <div className="fb-prop"><span>{t("Decimals")}</span><Dropdown disabled={disabled} value={f.decimals === undefined ? "" : String(f.decimals)} onChange={(v) => onChange({ decimals: v ? Number(v) : undefined })}
      options={[{ value: "", label: t("As typed") }, ...DECIMALS]} /></div>
    <label className="fb-prop"><span>{t("Unit")}</span><input value={f.unit ?? ""} disabled={disabled} maxLength={40} placeholder={t("e.g. baht, people")} onChange={(x) => onChange({ unit: x.target.value || undefined })} /></label>
  </div>;
}

/** What a file question takes. */
export function FileProps({ f, upd, disabled, example = true }: { /** a form can keep an example file */ example?: boolean; f: Pick<F, "accept" | "maxMB" | "max" | "example">; upd: (p: Partial<F>) => void; disabled?: boolean }) {
  const lim = useFileLimits(), most = lim ? lim.maxBytes / (1 << 20) : undefined;
  const n = (x: string, whole: boolean) => { const v = Number(x); return x === "" || !(v > 0) ? undefined : whole ? Math.max(1, Math.floor(v)) : v; };
  return <>
    <div className="fb-prop"><span>{t("Accepted kinds of files")}</span><Dropdown multiple disabled={disabled} options={FILE_KINDS.map((k) => ({ value: k.value, label: t(k.label) }))} value={f.accept ?? []} placeholder={t("All kinds the system accepts")} onChange={(v: string[]) => upd({ accept: v?.length ? v : undefined })} /></div>
    <div className="fb-row2">
      <label className="fb-prop"><span>{t("Largest size (MB)")}</span><input type="number" min="0" step="any" disabled={disabled} value={f.maxMB ?? ""} placeholder={most ? String(most) : ""} onChange={(x) => upd({ maxMB: n(x.target.value, false) })} /></label>
      <label className="fb-prop"><span>{t("Most files")}</span><input type="number" min="1" step="1" disabled={disabled} value={f.max ?? ""} placeholder={t("No limit")} onChange={(x) => upd({ max: n(x.target.value, true) })} /></label>
    </div>
    {!!most && !!f.maxMB && f.maxMB > most && <div className="ferr">{t("The system takes no file larger than")} {most} MB</div>}
    {example && <FormFilePick label={t("Example file")} file={f.example} onChange={(x) => upd({ example: x })} />}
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
            <input value={o.label} disabled={disabled} aria-label={`${t("Option")} ${i + 1}`} placeholder={t("Label")} onChange={(x) => set(i, { label: x.target.value, sample: undefined })}
              onBlur={() => { if (fresh(o) && /[A-Za-z]/.test(o.label)) set(i, { value: identKey(o.label, "option", options.filter((_, j) => j !== i).map((y) => y.value)) }); }} />
            <input className="mono dev-only-inline" disabled={disabled} value={o.value} placeholder="value" aria-label={t("Stored value")} onChange={(x) => set(i, { value: x.target.value })} />
            <TonePick value={o.color} disabled={disabled} label={o.label} onChange={(color) => set(i, { color })} />
            <button type="button" className="fb-x" disabled={disabled} aria-label={t("Remove")} onClick={() => onChange(options.filter((_, j) => j !== i))}>×</button>
          </div>
        ))}
        {many !== undefined ? <>
          <textarea autoFocus rows={5} value={many} aria-label={t("One choice per line")} placeholder={t("One choice per line")} onChange={(x) => setMany(x.target.value)} />
          <div className="pk-add"><button type="button" className="btn-s" onClick={() => { onChange(many.split("\n").map((x) => x.trim()).filter(Boolean).reduce((xs, x) => (xs.some((o) => o.label === x) ? xs : add(x, xs)), options)); setMany(undefined); }}>{t("Add")}</button>
            <button type="button" className="link" onClick={() => setMany(undefined)}>{t("Cancel")}</button></div>
        </> : !disabled && <div className="pk-add">
          <button type="button" className="link" onClick={() => onChange(add(`${t("Option")} ${options.length + 1}`, options).map((o, i) => (i === options.length ? { ...o, sample: true } : o)))}>+ {t("Add option")}</button>
          <button type="button" className="link" onClick={() => setMany("")}>{t("Paste a list")}</button>
        </div>}
      </div>
    </div>
  );
}

const COL_TYPES: [string, string][] = [["text", "Text"], ["textarea", "Long text"], ["number", "Number"], ["money", "Amount"], ["date", "Date"], ["select", "Dropdown"], ["checkbox", "Checkbox"], ["user", "Person"], ["org", "Organisation"], ["file", "File"]];
const num = (c: F) => c.type === "number" || c.type === "money";

/** The columns of a table: one line each, opened to set the rest. A column can be a table of its own. */
export function ColumnsEditor({ cols, onChange, above = [], depth = 0, disabled, inForm = true, outer = [], fill }: {
  cols: F[]; onChange: (c: F[]) => void; disabled?: boolean; depth?: number; /** columns of a form, not of case data */ inForm?: boolean;
  /** What a calculation may use besides the columns of the same row. */
  above?: PickField[];
  /** Fields around the table: choices of a column can depend on them. fill: a choice may fill in other columns. */
  outer?: F[]; fill?: boolean;
}) {
  const [open, setOpen] = useState(-1);
  const set = (i: number, p: Partial<F>) => onChange(cols.map((c, j) => (j === i ? { ...c, ...p } : c)));
  const types = [...COL_TYPES.map(([value, l]) => ({ value, label: t(l) })), ...(depth < 1 ? [{ value: "table", label: t("Table in the row") }] : [])];
  const add = () => { const label = `${t("Column")} ${cols.length + 1}`; onChange([...cols, { key: identKey("", "col", cols.map((c) => c.key).concat("col")), label, type: "text", sample: true }]); setOpen(cols.length); };
  return (
    <div className="fb-prop"><span>{t("Columns")}</span>
      <div className="fb-rows">
        {cols.map((c, i) => (
          <div key={i} className={"fc" + (open === i ? " on" : "")}>
            <button type="button" className="fc-h" aria-expanded={open === i} onClick={() => setOpen(open === i ? -1 : i)}>
              <span>{c.label || c.key}{c.required ? " *" : ""}</span>
              <small>{types.find((x) => x.value === c.type)?.label ?? c.type}{c.calc ? `, ${t("Calculated")}` : ""}{c.total ? ", Σ" : ""}</small>
            </button>
            {open === i && <div className="fc-b">
              <div className="fb-prop"><span>{t("Column name")}</span><input value={c.label} disabled={disabled} onChange={(x) => set(i, { label: x.target.value, sample: undefined })} /></div>
              <div className="fb-prop dev-only"><span>{t("Variable name")}</span><input className="mono" value={c.key} disabled={disabled} onChange={(x) => set(i, { key: x.target.value.replace(/[^\w]/g, "") })} /></div>
              <div className="fb-prop"><span>{t("Type")}</span><Dropdown options={types} value={c.type} disabled={disabled}
                onChange={(v) => set(i, { type: v || "text", calc: undefined, total: undefined, notBefore: undefined, notAfter: undefined, ...(v === "number" || v === "money" ? {} : { min: undefined, max: undefined, decimals: undefined, unit: undefined, accept: undefined, maxMB: undefined, example: undefined }), ...(v === "table" && !c.columns?.length ? { columns: [{ key: "item", label: t("Item"), type: "text" }] } : {}), ...(v !== "select" ? { from: undefined, other: undefined } : {}), ...(v === "select" && !c.options?.length && !c.from ? { options: [{ value: "option", label: t("Option A"), sample: true }] } : {}) })} /></div>
              {c.type === "select" && <ChoiceSource f={c} beside={cols} outer={outer} fill={fill} disabled={disabled} onChange={(p) => set(i, p)} />}
              {c.type === "table" && <ColumnsEditor cols={c.columns ?? []} outer={[...outer, ...cols]} fill={fill} depth={depth + 1} inForm={inForm} disabled={disabled} above={[...formPicks(cols.filter((_, j) => j !== i)), ...above]} onChange={(x) => set(i, { columns: x })} />}
              {c.type === "date" && <div className="fb-prop"><span>{t("Calculated from")}</span>
                <DatePicker expr={c.calc} disabled={disabled} fields={[...formPicks(cols.filter((_, j) => j !== i)), ...above]} onChange={(x) => set(i, { calc: x, ...(x ? { required: undefined } : {}) })} /></div>}
              {c.type === "date" && !c.calc && inForm && <DayLimits f={c} disabled={disabled} dates={[...cols, ...outer].filter((x) => x.type === "date" && x !== c)} onChange={(p) => set(i, p)} />}
              {num(c) && <>
                <div className="fb-prop"><span>{t("Calculated from")}</span>
                  <FormulaPicker expr={c.calc} disabled={disabled} fields={[...formPicks(cols.filter((_, j) => j !== i)), ...above]} onChange={(x) => set(i, { calc: x, ...(x ? { required: undefined, min: undefined, max: undefined } : {}) })} /></div>
                <NumberLook f={c} disabled={disabled} onChange={(p) => set(i, p)} />
                {!c.calc && <Limits min={c.min} max={c.max} disabled={disabled} onChange={(p) => set(i, p)} />}
                <Toggle label={t("Show the total under the table")} disabled={disabled} on={!!c.total} set={(v) => set(i, { total: v || undefined })} />
              </>}
              {c.type === "file" && <FileProps f={c} upd={(p) => set(i, p)} disabled={disabled} example={inForm} />}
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
