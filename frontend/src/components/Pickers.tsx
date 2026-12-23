"use client";
// Conditions and calculations put together by choosing, used by every builder
// (flow, stages, forms, case data). What is chosen is kept as an expression;
// one that says more than choosing can show stays as text and is not touched.
import { useEffect, useRef, useState } from "react";
import { CaseModel, Cond, CondRule, Field as F } from "@/lib/api";
import Dropdown from "@/components/Dropdown";
import { compileCond, compileFormula, Formula, readCond, readFormula, Term } from "@/lib/cond";
import { pickFields, type PickField } from "@/lib/datafields";
import { t } from "@/lib/i18n";

export { pickFields, type PickField };

const SAME: Record<string, string> = { money: "number", select: "choice", radio: "choice", enum: "choice", multiselect: "list", checkbox: "boolean", longtext: "text", textarea: "text" };
const kindOf = (f?: PickField) => (!f ? "text" : SAME[f.type] ?? f.type);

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
// a yes/no field may bring its own words: the outcome of an approval does
const yesNo = (f?: PickField) => f?.options?.length ? f.options : [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }];

/** A condition in words: "Amount more than 500,000 and Type is Vehicle". */
export function condWords(c: Cond | undefined, fields: PickField[]): string {
  return (c?.rules ?? []).map((r) => {
    const f = fields.find((x) => x.value === r.field), k = kindOf(f);
    const op = t(opsOf(k).find((o) => o.value === r.op)?.label ?? r.op);
    const right = r.op === "empty" || r.op === "filled" ? "" : r.other ? fields.find((x) => x.value === r.other)?.label ?? r.other
      : k === "boolean" ? yesNo(f).find((o) => o.value === String(r.value))?.label ?? r.value : f?.options?.find((o) => String(o.value) === r.value)?.label ?? (k === "number" && r.value ? Number(r.value).toLocaleString() : r.value ?? "");
    return `${f?.label ?? r.field} ${op}${right ? ` ${right}` : ""}`;
  }).join(` ${t(c?.any ? "or" : "and")} `);
}

export function CondEditor({ cond, fields, onChange, disabled, add = "Add condition" }: { cond?: Cond; fields: PickField[]; onChange: (c?: Cond) => void; disabled?: boolean; add?: string }) {
  const rules = cond?.rules ?? [];
  const set = (rs: CondRule[], any = cond?.any) => onChange(rs.length ? { any, rules: rs } : undefined);
  const setRule = (i: number, r: CondRule) => set(rules.map((x, j) => (j === i ? r : x)));
  const start = (f?: PickField): CondRule => { const k = kindOf(f); return { field: f?.value ?? "", op: opsOf(k)[0].value, ...(k === "boolean" ? { value: "true" } : {}) }; };
  return (
    <div className="pk">
      {rules.map((r, i) => {
        const f = fields.find((x) => x.value === r.field), k = kindOf(f);
        const needs = r.op !== "empty" && r.op !== "filled";
        const opts = k === "boolean" ? yesNo(f) : f?.options?.map((o) => ({ value: String(o.value), label: o.label }));
        // a field can be compared with another of the same kind
        const others = ["number", "date"].includes(k) ? fields.filter((x) => x.value !== r.field && kindOf(x) === k) : [];
        const ops = opsOf(k).some((o) => o.value === r.op) ? opsOf(k) : [...opsOf(k), { value: r.op, label: r.op }];
        return (
          <div key={i}>
            {i > 0 && <button type="button" className="pk-join" disabled={disabled} title={t("Change between and / or")} onClick={() => set(rules, !cond?.any)}>{t(cond?.any ? "or" : "and")}</button>}
            <div className="pk-rule">
              <Dropdown options={fields} value={r.field} disabled={disabled} fmt={(v) => v} onChange={(v) => setRule(i, start(fields.find((x) => x.value === v)))} placeholder="Field" />
              <button type="button" className="pk-x" disabled={disabled} aria-label={t("Remove")} onClick={() => set(rules.filter((_, j) => j !== i))}>×</button>
              <Dropdown options={ops.map((o) => ({ value: o.value, label: t(o.label) }))} value={r.op} disabled={disabled} onChange={(v) => setRule(i, { ...r, op: v })} />
              {!needs ? <span /> : r.other !== undefined
                ? <Dropdown options={others} value={r.other} disabled={disabled} onChange={(v) => setRule(i, { ...r, other: v })} placeholder="Field" />
                : opts?.length ? <Dropdown options={opts} value={r.value} disabled={disabled} onChange={(v) => setRule(i, { ...r, value: v })} placeholder="Value" />
                : <input type={k === "date" ? "date" : k === "number" ? "number" : "text"} step="any" aria-label={t("Value")} placeholder={t("Value")} value={r.value ?? ""} disabled={disabled} onChange={(x) => setRule(i, { ...r, value: x.target.value })} />}
              {needs && others.length > 0 && <button type="button" className="link pk-swap" disabled={disabled}
                onClick={() => setRule(i, r.other !== undefined ? { field: r.field, op: r.op } : { field: r.field, op: r.op, other: others[0].value, ...(k === "date" ? { kind: "date" as const } : {}) })}>
                {t(r.other !== undefined ? "Compare with a value" : "Compare with another field")}</button>}
            </div>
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

const whole = (c: Cond): Cond => ({ ...c, rules: c.rules.filter((r) => r.field && (r.op === "empty" || r.op === "filled" || (r.other ?? r.value ?? "") !== "")) });

export function CondPicker({ expr, fields, onChange, disabled, add }: { expr?: string; fields: PickField[]; onChange: (x?: string) => void; disabled?: boolean; add?: string }) {
  const { v, set, type } = usePicked<Cond>(expr, readCond, (c) => compileCond(whole(c)), onChange);
  if (!v) return <ByHand value={expr ?? ""} onChange={type} onReset={() => set({ rules: [] })} disabled={disabled} />;
  return <CondEditor cond={v} fields={fields} disabled={disabled} add={add} onChange={(c) => set(c ?? { rules: [] })} />;
}

const SIGNS = [{ value: "+", label: "+" }, { value: "-", label: "−" }, { value: "*", label: "×" }, { value: "/", label: "÷" }];
const isNumber = (s: string) => s === "" || !isNaN(Number(s));

/** A calculated value: fields, totals and numbers, worked out from the top down. */
export function FormulaPicker({ expr, fields, onChange, disabled }: { expr?: string; fields: PickField[]; onChange: (x?: string) => void; disabled?: boolean }) {
  const { v, set, type } = usePicked<Formula>(expr, readFormula, (f) => compileFormula({ ...f, terms: f.terms.filter((x) => x.of !== "") }), onChange);
  const nums = fields.filter((f) => kindOf(f) === "number");
  if (!v) return <ByHand value={expr ?? ""} onChange={type} onReset={() => set({ terms: [] })} disabled={disabled} />;
  const setTerm = (i: number, p: Partial<Term>) => set({ ...v, terms: v.terms.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  return (
    <div className="pk">
      {v.terms.map((x, i) => (
        <div key={i} className="pk-term">
          {i ? <Dropdown options={SIGNS} value={x.op ?? "+"} disabled={disabled} onChange={(op) => setTerm(i, { op })} /> : <span className="pk-eq">=</span>}
          {isNumber(x.of)
            ? <input type="number" step="any" aria-label={t("Number")} placeholder={t("Number")} value={x.of} disabled={disabled} onChange={(e) => setTerm(i, { of: e.target.value })} />
            : <Dropdown options={nums} value={x.of} disabled={disabled} onChange={(of) => setTerm(i, { of })} />}
          <button type="button" className="pk-x" disabled={disabled} aria-label={t("Remove")} onClick={() => set({ ...v, terms: v.terms.filter((_, j) => j !== i) })}>×</button>
        </div>
      ))}
      {!disabled && <div className="pk-add">
        <button type="button" className="link" disabled={!nums.length} onClick={() => set({ ...v, terms: [...v.terms, { op: "+", of: nums[0].value }] })}>+ {t("Field")}</button>
        <button type="button" className="link" onClick={() => set({ ...v, terms: [...v.terms, { op: "*", of: "1" }] })}>+ {t("Number")}</button>
        {v.terms.length > 1 && <button type="button" className="link" onClick={() => set({ ...v, digits: v.digits === undefined ? 2 : undefined })}>{t(v.digits === undefined ? "Round to 2 decimals" : "Do not round")}</button>}
      </div>}
      {v.terms.length > 2 && <div className="small muted">{t("Worked out from the top down, one line after the other.")}</div>}
    </div>
  );
}

/** Choosing in place of typing for fields of forms: F to PickField. */
export const formPicks = (fields: F[], model?: CaseModel | null): PickField[] => pickFields(model, [{ key: "", name: "", schema: { fields } }]);
