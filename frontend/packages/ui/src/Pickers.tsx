"use client";
// Conditions and calculations put together by choosing, used by every builder
// (flow, stages, forms, case data). What is chosen is kept as an expression;
// one that says more than choosing can show stays as text and is not touched.
import { useEffect, useRef, useState } from "react";
import type { DataModel, Cond, CondRule, Field as F } from "@lowcode/core/types";
import Dropdown from "./Dropdown";
import { compileCond, compileDate, compileFormula, Formula, openRule, readCond, readDate, readFormula, Term } from "@lowcode/core/cond";
import { pickFields, type PickField } from "@lowcode/core/datafields";
import { money } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import { nameNow } from "@lowcode/core/lists";
import ListChoice from "./ListChoice";

export { pickFields, type PickField };

const SAME: Record<string, string> = { money: "number", select: "choice", radio: "choice", enum: "choice", multiselect: "list", checkbox: "boolean", longtext: "text", textarea: "text" };
const kindOf = (f?: PickField) => (!f ? "text" : SAME[f.type] ?? f.type);

// "sum:items.price?kind=new": the total of the rows whose kind is new
const baseOf = (of: string) => (of.startsWith("sum:") ? of.split("?")[0] : of);
const partOf = (of: string) => { const m = /\?(\w+)=([^]*)$/.exec(of); return m ? { by: m[1], value: m[2] } : undefined; };
const find = (fields: PickField[], of?: string) => (of ? fields.find((x) => x.value === baseOf(of)) : undefined);
const named = (fields: PickField[], of: string) => {
  const f = find(fields, of), p = partOf(of), c = p && f?.where?.find((x) => x.key === p.by);
  return `${f?.label ?? of}${p ? ` (${c?.label ?? p.by}: ${c?.options?.find((o) => o.value === p.value)?.label ?? (p.value === "true" ? t("Yes") : p.value === "false" ? t("No") : p.value)})` : ""}`;
};

/** Of a total: all rows, or only those where a column has a value. */
function RowsWhere({ of, fields, onChange, disabled }: { of: string; fields: PickField[]; onChange: (of: string) => void; disabled?: boolean }) {
  const cols = find(fields, of)?.where ?? [], p = partOf(of), base = baseOf(of);
  if (!cols.length) return null;
  const first = (key: string) => { const c = cols.find((x) => x.key === key); return c?.options?.[0]?.value ?? (c && ["checkbox", "boolean"].includes(c.type) ? "true" : ""); };
  if (!p) return disabled ? null : <div className="pk-where"><button type="button" className="link" onClick={() => onChange(`${base}?${cols[0].key}=${first(cols[0].key)}`)}>{t("Only some rows")}</button></div>;
  const c = cols.find((x) => x.key === p.by), opts = c && ["checkbox", "boolean"].includes(c.type) ? [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }] : c?.options;
  return <div className="pk-where">
    <Dropdown disabled={disabled} options={cols.map((x) => ({ value: x.key, label: x.label }))} value={p.by} fmt={(v) => v} onChange={(k) => k && onChange(`${base}?${k}=${first(k)}`)} />
    <span>{t("is")}</span>
    {opts?.length ? <Dropdown disabled={disabled} options={opts} value={p.value} onChange={(v) => onChange(`${base}?${p.by}=${v ?? ""}`)} />
      : <input aria-label={t("Value")} placeholder={t("Value")} value={p.value} disabled={disabled} onChange={(x) => onChange(`${base}?${p.by}=${x.target.value}`)} />}
    <button type="button" className="pk-x" disabled={disabled} aria-label={t("All rows")} title={t("All rows")} onClick={() => onChange(base)}>×</button>
  </div>;
}

type Op = { value: CondRule["op"]; label: string };
const FILLED: Op[] = [{ value: "filled", label: "is filled" }, { value: "empty", label: "is empty" }];
const OPS: Record<string, Op[]> = {
  number: [{ value: "gt", label: "more than" }, { value: "gte", label: "at least" }, { value: "lt", label: "less than" }, { value: "lte", label: "at most" }, { value: "eq", label: "equal to" }, { value: "ne", label: "not equal to" }, ...FILLED],
  date: [{ value: "lt", label: "before" }, { value: "lte", label: "on or before" }, { value: "gt", label: "after" }, { value: "gte", label: "on or after" }, { value: "eq", label: "on" }, ...FILLED],
  list: [{ value: "has", label: "includes" }, ...FILLED],
  boolean: [{ value: "eq", label: "is" }],
  choice: [{ value: "eq", label: "is" }, { value: "ne", label: "is not" }, ...FILLED],
  text: [{ value: "eq", label: "is" }, { value: "ne", label: "is not" }, ...FILLED],
};
const opsOf = (k: string) => OPS[k] ?? OPS.text;
/** A choice or a text that looks like a number or yes/no is marked as text: to the server "1" and 1 are two things. */
const written = (f: PickField | undefined, r: CondRule, value: string): CondRule => {
  const k = kindOf(f), text = !!f && !["number", "date", "boolean"].includes(k) && (value === "true" || value === "false" || (value.trim() !== "" && !isNaN(Number(value))));
  return { ...r, value, kind: text ? "text" : undefined };
};
// a yes/no field may bring its own words: the outcome of an approval does
const yesNo = (f?: PickField) => f?.options?.length ? f.options : [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }];

/** A condition in words: "Amount more than 500,000 and Type is Vehicle". */
export function condWords(c: Cond | undefined, fields: PickField[]): string {
  return (c?.rules ?? []).map((r) => {
    const f = find(fields, r.field), k = kindOf(f);
    const op = t(opsOf(k).find((o) => o.value === r.op)?.label ?? r.op);
    const right = r.op === "empty" || r.op === "filled" ? "" : r.other ? named(fields, r.other)
      : f?.list && r.value ? nameNow(f.list, r.value) : k === "boolean" ? yesNo(f).find((o) => o.value === String(r.value))?.label ?? r.value : f?.options?.find((o) => String(o.value) === r.value)?.label ?? (k === "number" && r.value ? (f?.money || f?.type === "money" ? money(r.value) : Number(r.value).toLocaleString()) : r.value ?? "");
    return `${named(fields, r.field)} ${op}${right ? ` ${right}` : openRule(r) ? ` … (${t("not finished")})` : ""}`;
  }).join(` ${t(c?.any ? "or" : "and")} `);
}

export function CondEditor({ cond, fields, onChange, disabled, add = "Add condition" }: { cond?: Cond; fields: PickField[]; onChange: (c?: Cond) => void; disabled?: boolean; add?: string }) {
  const rules = cond?.rules ?? [];
  const set = (rs: CondRule[], any = cond?.any) => onChange(rs.length ? { any, rules: rs } : undefined);
  const setRule = (i: number, r: CondRule) => set(rules.map((x, j) => (j === i ? r : x)));
  const start = (f?: PickField): CondRule => { const k = kindOf(f); return { field: f?.value ?? "", op: opsOf(k)[0].value, ...(k === "boolean" ? { value: "true" } : {}), ...(f?.list ? { kind: "text" as const } : {}) }; };
  return (
    <div className="pk">
      {rules.map((r, i) => {
        const f = find(fields, r.field), k = kindOf(f);
        const needs = r.op !== "empty" && r.op !== "filled";
        const opts = k === "boolean" ? yesNo(f) : f?.options?.map((o) => ({ value: String(o.value), label: o.label }));
        // a field can be compared with another of the same kind
        const others = ["number", "date"].includes(k) ? fields.filter((x) => (x.value !== baseOf(r.field) || !!x.where?.length) && kindOf(x) === k) : [];
        const ops = opsOf(k).some((o) => o.value === r.op) ? opsOf(k) : [...opsOf(k), { value: r.op, label: r.op }];
        return (
          <div key={i}>
            {i > 0 && <button type="button" className="pk-join" disabled={disabled} title={t("Change between and / or")} onClick={() => set(rules, !cond?.any)}>{t(cond?.any ? "or" : "and")}</button>}
            <div className={"pk-rule" + (openRule(r) ? " open" : "")}>
              <Dropdown options={fields} value={baseOf(r.field)} disabled={disabled} fmt={(v) => v} onChange={(v) => setRule(i, start(fields.find((x) => x.value === v)))} placeholder="Field" />
              <button type="button" className="pk-x" disabled={disabled} aria-label={t("Remove")} onClick={() => set(rules.filter((_, j) => j !== i))}>×</button>
              <Dropdown options={ops.map((o) => ({ value: o.value, label: t(o.label) }))} value={r.op} disabled={disabled} onChange={(v) => setRule(i, { ...r, op: v })} />
              {!needs ? <span /> : r.other !== undefined
                ? <Dropdown options={others} value={baseOf(r.other)} disabled={disabled} onChange={(v) => setRule(i, { ...r, other: v })} placeholder="Field" />
                : f?.list ? <ListChoice f={{ key: "", label: "", type: "select", from: { list: f.list } }} v={r.value} ro={disabled} set={(v) => setRule(i, { ...r, value: v ?? "", kind: "text" })} a={{ "aria-label": t("Value") }} />
                : opts?.length ? <Dropdown options={opts} value={r.value} disabled={disabled} onChange={(v) => setRule(i, written(f, r, v ?? ""))} placeholder="Value" />
                : <input type={k === "date" ? "date" : k === "number" ? "number" : "text"} step="any" aria-label={t("Value")} placeholder={t("Value")} value={r.value ?? ""} disabled={disabled} onChange={(x) => setRule(i, written(f, r, x.target.value))} />}
              <RowsWhere of={r.field} fields={fields} disabled={disabled} onChange={(x) => setRule(i, { ...r, field: x })} />
              {needs && r.other && <RowsWhere of={r.other} fields={fields} disabled={disabled} onChange={(x) => setRule(i, { ...r, other: x })} />}
              {needs && others.length > 0 && <button type="button" className="link pk-swap" disabled={disabled}
                onClick={() => setRule(i, r.other !== undefined ? { field: r.field, op: r.op } : { field: r.field, op: r.op, other: others[0].value, ...(k === "date" ? { kind: "date" as const } : {}) })}>
                {t(r.other !== undefined ? "Compare with a value" : "Compare with another field")}</button>}
            </div>
            {openRule(r) && <div className="pk-open" role="note">{t("Not finished: say what it is compared with. Until then this cannot be published.")}</div>}
          </div>
        );
      })}
      {!disabled && <button type="button" className="link" disabled={!fields.length} onClick={() => set([...rules, start(fields[0])])}>+ {t(add)}</button>}
      {!fields.length && <div className="small muted">{t("Add case data first; conditions ask about it.")}</div>}
    </div>
  );
}

/** Text written by hand that choosing cannot show: kept, and replaced only on request. */
function ByHand({ value, onChange, onReset, disabled, placeholder }: { value: string; onChange: (x?: string) => void; onReset: () => void; disabled?: boolean; placeholder?: string }) {
  return <div className="pk">
    <input className="mono" value={value} disabled={disabled} placeholder={placeholder} aria-label={t("Expression")} onChange={(x) => onChange(x.target.value || undefined)} />
    {!disabled && <button type="button" className="link" onClick={onReset}>{t("Start again by choosing")}</button>}
  </div>;
}

/** Keeps what is half chosen on the screen; only a change from outside replaces it. */
function usePicked<T>(expr: string | undefined, read: (x?: string) => T | undefined, write: (v: T) => string | undefined, onChange: (x?: string) => void) {
  const sent = useRef(expr ?? "");
  const [v, setV] = useState<T | undefined>(() => read(expr));
  useEffect(() => { if ((expr ?? "") !== sent.current) { sent.current = expr ?? ""; setV(read(expr)); } }, [expr]); // eslint-disable-line react-hooks/exhaustive-deps
  const set = (x: T) => { setV(x); sent.current = write(x) ?? ""; onChange(sent.current || undefined); };
  const type = (x?: string) => { sent.current = x ?? ""; onChange(x); };
  return { v, set, type };
}

export function CondPicker({ expr, fields, onChange, disabled, add }: { expr?: string; fields: PickField[]; onChange: (x?: string) => void; disabled?: boolean; add?: string }) {
  const { v, set, type } = usePicked<Cond>(expr, readCond, compileCond, onChange);
  if (!v) return <ByHand value={expr ?? ""} onChange={type} onReset={() => set({ rules: [] })} disabled={disabled} />;
  return <CondEditor cond={v} fields={fields} disabled={disabled} add={add} onChange={(c) => set(c ?? { rules: [] })} />;
}

const SIGNS = [{ value: "+", label: "+" }, { value: "-", label: "−" }, { value: "*", label: "×" }, { value: "/", label: "÷" }];
/** How many decimals a number can have, with an example. */
export const DECIMALS = [0, 1, 2, 3, 4, 5, 6].map((d) => ({ value: String(d), label: `${d}  (${(1234).toFixed(d).replace(/^1/, "1,")})` }));
const isNumber = (s: string) => s === "" || !isNaN(Number(s));

/** A calculated value: fields, totals and numbers, worked out from the top down. */
export function FormulaPicker({ expr, fields, onChange, disabled }: { expr?: string; fields: PickField[]; onChange: (x?: string) => void; disabled?: boolean }) {
  const { v, set, type } = usePicked<Formula>(expr, readFormula, (f) => compileFormula({ ...f, terms: f.terms.filter((x) => x.of !== "") }), onChange);
  const nums = fields.filter((f) => kindOf(f) === "number");
  if (!v) return <ByHand value={expr ?? ""} onChange={type} onReset={() => set({ terms: [] })} disabled={disabled} />;
  const dates = fields.filter((f) => kindOf(f) === "date");
  const setTerm = (i: number, p: Partial<Term>) => set({ ...v, terms: v.terms.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  return (
    <div className="pk">
      {v.terms.map((x, i) => (
        <div key={i} className="pk-term">
          {i ? <Dropdown options={SIGNS} value={x.op ?? "+"} disabled={disabled} onChange={(op) => setTerm(i, { op })} /> : <span className="pk-eq">=</span>}
          {isNumber(x.of)
            ? <input type="number" step="any" aria-label={t("Number")} placeholder={t("Number")} value={x.of} disabled={disabled} onChange={(e) => setTerm(i, { of: e.target.value })} />
            : between(x.of) ? <Between of={x.of} dates={dates} disabled={disabled} onChange={(of) => setTerm(i, { of })} />
            : <Dropdown options={nums} value={baseOf(x.of)} disabled={disabled} onChange={(of) => setTerm(i, { of })} />}
          <button type="button" className="pk-x" disabled={disabled} aria-label={t("Remove")} onClick={() => set({ ...v, terms: v.terms.filter((_, j) => j !== i) })}>×</button>
          <RowsWhere of={x.of} fields={fields} disabled={disabled} onChange={(of) => setTerm(i, { of })} />
        </div>
      ))}
      {!disabled && <div className="pk-add">
        <button type="button" className="link" disabled={!nums.length} onClick={() => set({ ...v, terms: [...v.terms, { op: "+", of: nums[0].value }] })}>+ {t("Field")}</button>
        <button type="button" className="link" onClick={() => set({ ...v, terms: [...v.terms, { op: "*", of: "1" }] })}>+ {t("Number")}</button>
        {dates.length > 1 && <button type="button" className="link" onClick={() => set({ ...v, terms: [...v.terms, { op: "+", of: `days+:${dates[0].value}:${dates[1].value}` }] })}>+ {t("Time between two dates")}</button>}
      </div>}
      {v.terms.length > 0 && <div className="pk-round"><span className="small muted">{t("Round to")}</span><Dropdown disabled={disabled} value={v.digits === undefined ? "" : String(v.digits)} onChange={(d) => set({ ...v, digits: d ? Number(d) : undefined })}
        options={[{ value: "", label: t("Do not round") }, ...DECIMALS.map((x) => ({ value: x.value, label: `${x.label.split(" ")[0]} ${t("decimals")}` }))]} /></div>}
      {v.terms.length > 2 && <div className="small muted">{t("Worked out from the top down, one line after the other.")}</div>}
    </div>
  );
}

const between = (of: string) => /^(days|months)(\+?):(\w+):(\w+)$/.exec(of);
/** The days or months from one date to another. */
function Between({ of, dates, onChange, disabled }: { of: string; dates: PickField[]; onChange: (of: string) => void; disabled?: boolean }) {
  const [, unit, last, from, to] = between(of)!;
  const put = (p: { unit?: string; last?: string; from?: string; to?: string }) => onChange(`${p.unit ?? unit}${p.last ?? last}:${p.from ?? from}:${p.to ?? to}`);
  return <div className="pk-dates">
    <Dropdown disabled={disabled} options={[{ value: "days", label: t("Number of days") }, { value: "months", label: t("Number of whole months") }]} value={unit} onChange={(x) => x && put({ unit: x })} />
    <div><span>{t("from")}</span><Dropdown disabled={disabled} options={dates} value={from} onChange={(x) => x && put({ from: x })} /></div>
    <div><span>{t("to")}</span><Dropdown disabled={disabled} options={dates} value={to} onChange={(x) => x && put({ to: x })} /></div>
    <label className="chk"><input type="checkbox" disabled={disabled} checked={!!last} onChange={(x) => put({ last: x.target.checked ? "+" : "" })} /> {t("Count the last day too")}</label>
  </div>;
}

/** A calculated date: a date of the form and so many days after it. */
export function DatePicker({ expr, fields, onChange, disabled }: { expr?: string; fields: PickField[]; onChange: (x?: string) => void; disabled?: boolean }) {
  const { v, set, type } = usePicked(expr, readDate, compileDate, onChange);
  const dates = fields.filter((f) => kindOf(f) === "date"), nums = fields.filter((f) => kindOf(f) === "number" && !f.value.includes(":"));
  if (!v) return <ByHand value={expr ?? ""} onChange={type} onReset={() => set({ from: "", days: "" })} disabled={disabled} />;
  if (!v.from) return disabled ? <span className="muted">-</span> : <div className="pk"><button type="button" className="link" disabled={!dates.length} onClick={() => set({ from: dates[0].value, days: "30" })}>+ {t("A date and some days")}</button>
    {!dates.length && <div className="small muted">{t("Add another date first.")}</div>}</div>;
  return <div className="pk">
    <div className="pk-term"><span className="pk-eq">=</span><Dropdown disabled={disabled} options={dates} value={v.from} onChange={(from) => from && set({ ...v, from })} />
      <button type="button" className="pk-x" disabled={disabled} aria-label={t("Remove")} onClick={() => set({ from: "", days: "" })}>×</button></div>
    <div className="pk-term"><span className="pk-eq">+</span>{isNumber(v.days) ? <input type="number" step="1" disabled={disabled} aria-label={t("Number of days")} value={v.days} onChange={(x) => set({ ...v, days: x.target.value })} />
      : <Dropdown disabled={disabled} options={nums} value={v.days} onChange={(days) => days && set({ ...v, days })} />}<span className="small">{t("days")}</span></div>
    {!disabled && nums.length > 0 && <button type="button" className="link" onClick={() => set({ ...v, days: isNumber(v.days) ? nums[0].value : "30" })}>{t(isNumber(v.days) ? "Take the days from a field" : "Write the number of days")}</button>}
  </div>;
}

/** Choosing in place of typing for fields of forms: F to PickField. */
export const formPicks = (fields: F[], model?: DataModel | null): PickField[] => pickFields(model, [{ key: "", name: "", schema: { fields } }]);
