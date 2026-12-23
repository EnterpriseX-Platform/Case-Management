"use client";
// Renders a low-code form schema. Used by task screens and by the form
// builder preview.
import { locale, t } from "@/lib/i18n";
import { useOutside } from "@/lib/outside";
import { usePurposes } from "@/lib/privacy";
import { tx } from "@/lib/text";
import DateInput from "./DateInput";
import Dropdown from "./Dropdown";
import { FileField } from "./Files";
import { Field as F, FormPage, Organization, api } from "@/lib/api";
import { fieldValue, money } from "@/lib/format";
import { visible } from "@/lib/expr";
import { evalCond } from "@/lib/cond";
import { computeForm } from "@/lib/formcalc";
import { peopleOptions, usePeople } from "@/lib/people";
import { CaseInput } from "./CaseInput";
import { Fragment, useEffect, useId, useState } from "react";

type Props = {
  fields: F[];
  data: Record<string, any>;
  onChange: (d: Record<string, any>) => void;
  readOnly?: boolean;
  errors?: Record<string, string>;
  pages?: FormPage[];
  /** The page shown, when the screen around the form has the page buttons. */
  page?: number;
  onPage?: (i: number) => void;
  /** What the case holds beside this form: conditions may ask for it. */
  above?: Record<string, any>;
};

/** Whether a field is shown for the current data (no-code rule, or expression). */
export const isShown = (f: F, data: Record<string, any>) => (f.show ? evalCond(f.show, data) : visible(f.visibleIf, data));
const isLocked = (f: F, data: Record<string, any>) => !!f.readOnly || !!f.calc || (!!f.lock?.rules?.length && evalCond(f.lock, data));
/** Pages that apply to this data (a page can be skipped by its condition). */
export const activePages = (pages: FormPage[] | undefined, data: Record<string, any>) =>
  (pages ?? []).filter((p) => !(p.skip?.rules?.length && evalCond(p.skip, data)));

/** Initial values from field defaults ("today" for dates). */
export function withDefaults(fields: F[], data: Record<string, any>) {
  const out = { ...data };
  for (const f of fields) {
    if (out[f.key] !== undefined || f.default === undefined || f.default === "") continue;
    out[f.key] = f.default === "today" ? new Date().toISOString().slice(0, 10)
      : f.type === "number" || f.type === "money" ? Number(f.default) : f.type === "checkbox" ? f.default === "true" : f.default;
  }
  return out;
}

export default function FormRenderer({ fields, data, onChange, readOnly, errors = {}, pages, page: atPage, onPage: toPage, above }: Props) {
  const all = above ? { ...above, ...data } : data;
  const uid = useId();
  const set = (k: string, v: any, more?: Record<string, any>) => onChange(computeForm(fields, { ...data, ...more, [k]: v }, above));
  // apply defaults once for empty values
  useEffect(() => {
    const d = computeForm(fields, withDefaults(fields, data), above);
    if (!readOnly && Object.keys(d).some((k) => d[k] !== data[k])) onChange(d);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fields]);
  const act = activePages(pages, all);
  const [own, setOwn] = useState(0);
  const pi = Math.min(atPage ?? own, Math.max(act.length - 1, 0));
  const setPi = toPage ?? setOwn;
  const page = act.length > 1 ? act[pi] : undefined;
  // jump to the first page that has an error
  useEffect(() => {
    if (!act.length || toPage) return; // the screen around the form does it
    const bad = fields.find((f) => errors[f.key]);
    if (bad?.page) { const j = act.findIndex((p) => p.key === bad.page); if (j >= 0) setPi(j); }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [errors]);
  const onPage = (f: F) => !page || (f.page ?? act[0]?.key) === page.key;
  return (
    <div className="form-wrap">
      {page && !toPage && (
        <ol className="fsteps">
          {act.map((p, j) => <li key={p.key} className={j === pi ? "on" : j < pi ? "done" : ""}><button type="button" aria-current={j === pi ? "step" : undefined} onClick={() => setPi(j)}>{p.title}</button></li>)}
        </ol>
      )}
      <div className="form-grid">
        {fields.filter((f) => onPage(f) && isShown(f, all)).map((f) => f.type === "section" ? (
          <h4 key={f.key} className="fsection" style={{ gridColumn: "span 12" }}>{f.label}</h4>
        ) : (
          <div key={f.key} data-field={f.key} className={"fcell" + (errors[f.key] ? " bad" : "")} style={{ gridColumn: `span ${f.width || 12}`, ["--sm" as any]: `span ${f.widthSm || 12}` }}>
            <label className="fld-l" id={`${uid}${f.key}-l`} htmlFor={`${uid}${f.key}`}>{f.label}{f.required && f.type !== "display" && <span className="req" aria-hidden> *</span>}</label>
            <Input f={f} v={data[f.key]} set={(v, more) => set(f.key, v, more)} ro={readOnly || isLocked(f, all)}
              a={{ id: `${uid}${f.key}`, "aria-labelledby": `${uid}${f.key}-l`, "aria-required": f.required || undefined, "aria-invalid": !!errors[f.key] || undefined,
                "aria-describedby": [f.help && `${uid}${f.key}-h`, errors[f.key] && `${uid}${f.key}-e`].filter(Boolean).join(" ") || undefined }} />
            {f.help && <div className="muted small" id={`${uid}${f.key}-h`}>{f.help}</div>}
            {errors[f.key] && <div className="ferr" id={`${uid}${f.key}-e`}>{errors[f.key]}</div>}
          </div>
        ))}
      </div>
      {page && !toPage && (
        <div className="fpage-nav">
          <button type="button" className="btn-o" disabled={pi === 0} onClick={() => setPi(pi - 1)}>{t("Back")}</button>
          {pi < act.length - 1 && <button type="button" className="btn-o" onClick={() => setPi(pi + 1)}>{t("Next")}</button>}
        </div>
      )}
    </div>
  );
}

/** A question for consent: the words of the register, and yes or no, neither chosen before. */
function ConsentInput({ f, v, set, ro, a }: { f: F; v: any; set: (v: boolean) => void; ro?: boolean; a: Aria }) {
  const p = usePurposes()?.find((x) => x.key === f.purpose);
  return <div className="consent"><p>{tx(p?.text) || tx(p?.name)}</p>
    <div className="radios" role="radiogroup" {...a}>{([[true, "I agree"], [false, "I do not agree"]] as const).map(([x, l]) => <button key={l} type="button" role="radio" aria-checked={v === x} disabled={ro} className={"radio" + (v === x ? " on" : "")} onClick={() => set(x)}>{t(l)}</button>)}</div>
    <span className="small muted">{t(useOutside() ? "You can take it back at any time with the code you get." : "You can take it back at any time under My personal data.")}</span></div>;
}

/** Names and describes a control for screen readers. */
type Aria = { id?: string; "aria-label"?: string; "aria-labelledby"?: string; "aria-describedby"?: string; "aria-required"?: boolean; "aria-invalid"?: boolean };

export function Input({ f, v, set, ro, a = {} }: { f: F; v: any; set: (v: any, more?: Record<string, any>) => void; ro?: boolean; a?: Aria }) {
  const opts = (f.options ?? []).map((o) => ({ value: String(o.value), label: o.label }));
  switch (f.type) {
    case "display":
      return <div className="display">{typeof v === "number" ? money(v) : typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v) ? fieldValue(v, { type: "date" }) : String(v ?? "-")}</div>;
    case "textarea":
      return <textarea {...a} rows={3} value={v ?? ""} disabled={ro} onChange={(e) => set(e.target.value)} />;
    case "number":
    case "money":
      return <input {...a} inputMode="decimal" disabled={ro} className={f.type === "money" ? "num" : ""}
        value={ro && typeof v === "number" ? money(v) : v ?? ""} onChange={(e) => {
          const s = e.target.value.replace(/,/g, "");
          set(s === "" ? undefined : isNaN(Number(s)) ? s : Number(s));
        }} />;
    case "date":
      return <DateInput a={a} disabled={ro} value={v} onChange={set} />;
    case "case":
      return <CaseInput f={f} v={v} set={set} ro={ro} a={a} />;
    case "org":
      return <OrgInput v={v} set={set} ro={ro} a={a} />;
    case "user":
      return <UserInput opts={opts} v={v} set={set} ro={ro} a={a} />;
    case "select":
      return <Dropdown a={a} options={opts} value={v} onChange={set} disabled={ro} />;
    case "multiselect":
      return <Dropdown a={a} multiple options={opts} value={v ?? []} onChange={set} disabled={ro} allowCustom />;
    case "radio":
      return (
        <div className="radios" role="radiogroup" {...a}>
          {opts.map((o) => (
            <button type="button" key={o.value} disabled={ro} role="radio" aria-checked={String(v) === o.value}
              className={"radio" + (String(v) === o.value ? " on" : "")} onClick={() => set(o.value)}>{o.label}</button>
          ))}
        </div>
      );
    case "checkbox":
      return (
        <button {...a} type="button" role="checkbox" aria-checked={!!v} disabled={ro} className={"check" + (v ? " on" : "")} onClick={() => set(!v)}>
          {v ? "✓" : ""}
        </button>
      );
    case "consent":
      return <ConsentInput f={f} v={v} set={set} ro={ro} a={a} />;
    case "file":
      return <FileField value={v} onChange={set} readOnly={ro} multiple={f.max !== 1} />;
    case "table": {
      const rows: Record<string, any>[] = Array.isArray(v) ? v : [];
      const all = f.columns ?? [];
      // a table inside a row has the whole width under that row
      const cols = all.filter((c) => c.type !== "table"), inner = all.filter((c) => c.type === "table");
      const del = !ro && !f.fixedRows;
      const isNum = (c: F) => c.type === "number" || c.type === "money";
      const sums = cols.map((c) => c.total && isNum(c) ? rows.reduce((n, r) => n + (Number(r[c.key]) || 0), 0) : undefined);
      return (
        <div className="tin">
          <table className="tbl tbl-in" aria-label={a["aria-label"]} aria-labelledby={a["aria-labelledby"]} aria-describedby={a["aria-describedby"]}>
            <thead><tr>{cols.map((c) => <th key={c.key} scope="col" className={isNum(c) ? "num" : ""}>{c.label}</th>)}{del && <th><span className="sr">{t("Remove")}</span></th>}</tr></thead>
            <tbody>
              {rows.map((r, i) => (
                <Fragment key={i}>
                <tr className={inner.length ? "tin-p" : undefined}>
                  {cols.map((c) => (
                    <td key={c.key} data-label={c.label} className={isNum(c) ? "num" : ""}>
                      <Input f={c} v={r[c.key]} ro={ro || !!c.readOnly || !!c.calc} a={{ "aria-label": `${c.label} ${t("row")} ${i + 1}` }} set={(x, more) => {
                        const n = rows.slice(); n[i] = { ...r, ...more, [c.key]: x }; set(n);
                      }} />
                    </td>
                  ))}
                  {del && <td className="tin-x"><button type="button" className="link" aria-label={`${t("Remove")} ${t("row")} ${i + 1}`} onClick={() => set(rows.filter((_, j) => j !== i))}>{t("Remove")}</button></td>}
                </tr>
                {inner.map((c) => (
                  <tr key={c.key} className="tin-sub"><td colSpan={cols.length + (del ? 1 : 0)}>
                    <div className="tin-l">{c.label}</div>
                    <Input f={c} v={r[c.key]} ro={ro || !!c.readOnly} a={{ "aria-label": `${c.label} ${t("row")} ${i + 1}` }} set={(x) => { const n = rows.slice(); n[i] = { ...r, [c.key]: x }; set(n); }} />
                  </td></tr>
                ))}
                </Fragment>
              ))}
            </tbody>
            {rows.length > 0 && sums.some((n) => n !== undefined) && (
              <tfoot><tr>{cols.map((c, i) => <td key={c.key} data-label={sums[i] === undefined ? "" : c.label} className={isNum(c) ? "num" : ""}>{sums[i] !== undefined ? sums[i]!.toLocaleString(locale(), { maximumFractionDigits: 6 }) : i === 0 ? t("Total") : ""}</td>)}{del && <td />}</tr></tfoot>
            )}
          </table>
          {del && <button type="button" className="btn-s" onClick={() => set([...rows, {}])}>{t("Add row")}</button>}
        </div>
      );
    }
    default:
      return <input {...a} disabled={ro} value={v ?? ""} onChange={(e) => set(e.target.value)} />;
  }
}

const limits = (f: F, v: number) => (f.min !== undefined && v < f.min ? `${t("Must be at least")} ${money(f.min)}`
  : f.max !== undefined && v > f.max ? `${t("Must be at most")} ${money(f.max)}` : undefined);

/** The first cell of a table that is missing or wrong, in words. */
function tableError(f: F, v: unknown): string | undefined {
  for (const [i, r] of (Array.isArray(v) ? v : []).entries()) for (const c of f.columns ?? []) {
    const x = r?.[c.key], none = x === undefined || x === null || x === "" || (Array.isArray(x) && !x.length);
    const at = `${t("row")} ${i + 1}, ${c.label}: `;
    if (none) { if (c.required) return at + t("Required"); continue; }
    if (c.type === "number" || c.type === "money") {
      if (typeof x !== "number") return at + t("Must be a number");
      const y = limits(c, x); if (y) return at + y;
    }
    if (c.type === "table") { const y = tableError(c, x); if (y) return at + y; }
  }
}

/** Client-side mirror of the server validation for fast feedback. */
export function validate(fields: F[], data: Record<string, any>, pages?: FormPage[], above?: Record<string, any>) {
  const all = above ? { ...above, ...data } : data;
  const e: Record<string, string> = {};
  const skipped = new Set((pages ?? []).filter((p) => !activePages([p], all).length).map((p) => p.key));
  for (const f of fields) {
    if ((f.page && skipped.has(f.page)) || !isShown(f, all) || f.type === "display" || f.type === "section") continue;
    const v = data[f.key];
    const empty = v === undefined || v === null || v === "" || (Array.isArray(v) && !v.length);
    const say = (def: string) => (f.message ? f.message : def);
    if (f.required && empty) e[f.key] = t("Required");
    else if (f.type === "table") { const x = tableError(f, v); if (x) e[f.key] = x; }
    else if (!empty && (f.type === "number" || f.type === "money")) {
      if (typeof v !== "number") e[f.key] = t("Must be a number");
      else { const x = limits(f, v); if (x) e[f.key] = say(x); }
    } else if (!empty && typeof v === "string") {
      if (f.minLen && [...v].length < f.minLen) e[f.key] = say(`${t("At least")} ${f.minLen} ${t("characters")}`);
      else if (f.maxLen && [...v].length > f.maxLen) e[f.key] = say(`${t("At most")} ${f.maxLen} ${t("characters")}`);
      else if (f.pattern) { try { if (!new RegExp(`^(?:${f.pattern})$`).test(v)) e[f.key] = say(t("Wrong format")); } catch { /* bad pattern: server decides */ } }
    }
  }
  return e;
}

// People come from the accounts of the organisation; a list of its own in the
// form narrows it down.
function UserInput({ opts, v, set, ro, a }: { opts: { value: string; label: string }[]; v: any; set: (v: any) => void; ro?: boolean; a?: Aria }) {
  usePeople(!opts.length);
  return <Dropdown a={a} options={opts.length ? opts : peopleOptions([v])} value={v} onChange={set} disabled={ro} />;
}

// Organisations come from the organisation registry (in effect only); the
// value stored is the organisation code.
let orgCache: Promise<{ value: string; label: string }[]> | undefined;
function OrgInput({ v, set, ro, a }: { v: any; set: (v: any) => void; ro?: boolean; a?: Aria }) {
  const [opts, setOpts] = useState<{ value: string; label: string }[]>([]);
  useEffect(() => {
    orgCache ??= api.get<Organization[]>("/api/organizations")
      .then((os) => (os ?? []).map((o) => ({ value: o.code, label: o.name })))
      .catch(() => { orgCache = undefined; return []; });
    orgCache.then(setOpts);
  }, []);
  return <Dropdown a={a} options={opts} value={v} onChange={set} disabled={ro} />;
}
