"use client";
// Renders a low-code form schema. Used by task screens and by the form
// builder preview.
import { t } from "@lowcode/core/i18n";
import { useOutside } from "@lowcode/core/outside";
import { usePurposes } from "@lowcode/core/purposes";
import { tx } from "@lowcode/core/text";
import DateInput from "@lowcode/ui/DateInput";
import { orgOptions } from "@lowcode/core/orgs";
import Dropdown from "@lowcode/ui/Dropdown";
import { FileField } from "./Files";
import type { Field as F, FormPage } from "@lowcode/core/types";
import { fieldValue, money } from "@lowcode/core/format";
import { boxText, unitOf } from "@lowcode/core/numbers";
import FormNote, { FormFiles } from "./FormNote";
import { dayError, dayRange } from "@lowcode/core/dates";
import NumberInput from "@lowcode/ui/NumberInput";
import ScoreInput, { lackWords } from "./ScoreInput";
import { scoreGaps } from "./score";
import TableInput from "./TableInput";
import { startRows } from "./rows";
import { evalCond } from "@lowcode/core/cond";
import { asksNothing, computeForm } from "./formcalc";
import { empty, fixedFirst, isShown, judged, lockedNow, missing, stood } from "./judged";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { firstOf, follow, takesOther } from "@lowcode/core/choice";
import { useFirst } from "./first";
import { CaseInput } from "./CaseInput";
import { AskChange } from "./Points";
import ListChoice from "@lowcode/ui/ListChoice";
import { SimilarHint } from "./Similar";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { alive, arrange, type Layout, summary } from "./arrange";
import FormSummary from "./FormSummary";
import StepHead from "./StepHead";

type Props = {
  fields: F[];
  data: Record<string, any>;
  /** auto: the form filled in its first values by itself, nobody typed. */
  onChange: (d: Record<string, any>, auto?: boolean) => void;
  readOnly?: boolean;
  errors?: Record<string, string>;
  pages?: FormPage[];
  /** The page shown, when the screen around the form has the page buttons. */
  page?: number;
  onPage?: (i: number) => void;
  /** What the case holds beside this form: conditions may ask for it. */
  above?: Record<string, any>;
  /** How the questions are laid out, when nothing around the form does it. */
  layout?: Layout;
};

export { isShown };
const isLocked = (f: F, data: Record<string, any>) => !!f.readOnly || !!f.calc || lockedNow(f, data);
/** Its width on a computer, on a tablet and on a phone. */
const spans = (f: F) => ({ gridColumn: `span ${f.width || 12}`, ["--md" as any]: `span ${f.widthMd || f.width || 12}`, ["--sm" as any]: `span ${f.widthSm || 12}` });
/** Pages that apply to this data (a page can be skipped by its condition). */
export const activePages = (pages: FormPage[] | undefined, data: Record<string, any>) =>
  (pages ?? []).filter((p) => !(p.skip?.rules?.length && evalCond(p.skip, data)));

/** Initial values from field defaults ("today" for dates). */
export function withDefaults(fields: F[], data: Record<string, any>, first?: Record<string, string>, above?: Record<string, any>) {
  const out = { ...data };
  for (const f of fields) {
    if (f.type === "table" && out[f.key] === undefined && f.start?.length) out[f.key] = startRows(f);
    if (f.first) { const v = firstOf(f, first, above); if (out[f.key] === undefined && v !== undefined) out[f.key] = v; continue; }
    const v = out[f.key] === undefined ? fixedFirst(f) : undefined;
    if (v !== undefined) out[f.key] = v;
  }
  return out;
}

export default function FormRenderer({ fields: given, data, onChange, readOnly, errors = {}, pages: own1, page: atPage, onPage: toPage, above, layout = "sections" }: Props) {
  // what is only read was settled when it was sent
  const all = useMemo(() => (readOnly ? { ...above, ...data } : judged(given, data, above, own1)), [readOnly, given, data, above, own1]);
  const laid = useMemo(() => arrange(given, own1, toPage ? "sections" : layout), [given, own1, layout, toPage]);
  const { fields } = laid, pages = alive(laid, (f) => isShown(f, all));
  const uid = useId();
  const set = (k: string, v: any, more?: Record<string, any>) => onChange(computeForm(fields, follow(fields, { ...data, ...more, [k]: v }, k, data), above));
  const first = useFirst(fields);
  // apply defaults once for empty values
  useEffect(() => {
    const d = computeForm(fields, withDefaults(fields, data, first, above), above);
    if (!readOnly && Object.keys(d).some((k) => d[k] !== data[k])) onChange(d, true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fields, first]);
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
  const box = useRef<HTMLDivElement>(null);
  // a day outside its limits is said when it is chosen, not when the form is sent
  const early = (f: F) => { const x = f.type === "date" && !readOnly && !isLocked(f, all) ? dayError(f, data[f.key], all, fields, above?.[f.key]) : undefined; return x && (f.message || x); };
  const aside = layout === "aside" && !toPage && !readOnly, must = aside ? fields.filter((f) => f.required && isShown(f, all) && !asksNothing(f) && f.type !== "display") : [];
  const wrong = aside ? validate(fields, data, pages, above) : {};
  const body = (
    <div className="form-wrap" ref={box}>
      {page && !toPage && (layout === "steps" ? <StepHead steps={act.map((p) => ({ key: p.key, title: p.title, help: laid.helps?.[p.key], bad: fields.filter((f) => errors[f.key] && (f.page ?? act[0]?.key) === p.key).length }))} at={pi} onGo={setPi} /> :
        <ol className="fsteps">
          {act.map((p, j) => <li key={p.key} className={j === pi ? "on" : j < pi ? "done" : ""}><button type="button" aria-current={j === pi ? "step" : undefined} onClick={() => setPi(j)}>{p.title}</button></li>)}
        </ol>
      )}
      <div className="form-grid">
        {fields.filter((f) => onPage(f) && isShown(f, all)).map((f) => f.type === "section" ? (
          <div key={f.key} data-field={f.key} className="fsec" style={{ gridColumn: "span 12" }}><h4 className="fsection">{f.label}</h4>{f.help && <p className="fsection-h">{f.help}</p>}</div>
        ) : f.type === "note" ? (
          <div key={f.key} className="fcell" style={spans(f)}><FormNote f={f} /></div>
        ) : ((err) => (
          <div key={f.key} data-field={f.key} className={"fcell" + (f.type === "checkbox" ? " tick" : "") + (err ? " bad" : "")} style={spans(f)}>
            <label className="fld-l" id={`${uid}${f.key}-l`} htmlFor={`${uid}${f.key}`}>{f.label}{f.required && f.type !== "display" && <span className="req" aria-hidden> *</span>}</label><AskChange field={f.key} label={f.label} />
            <Input f={f} v={data[f.key]} set={(v, more) => set(f.key, v, more)} ro={readOnly || isLocked(f, all)} around={all} fields={fields}
              a={{ id: `${uid}${f.key}`, "aria-labelledby": `${uid}${f.key}-l`, "aria-required": f.required || undefined, "aria-invalid": !!err || undefined,
                "aria-describedby": [f.help && `${uid}${f.key}-h`, err && `${uid}${f.key}-e`].filter(Boolean).join(" ") || undefined }} />
            {f.help && <div className="muted small" id={`${uid}${f.key}-h`}>{f.help}</div>}
            {f.similar && !readOnly && <SimilarHint f={f} v={data[f.key]} />}
            {err && <div className="ferr" id={`${uid}${f.key}-e`}>{err}</div>}
          </div>
        ))(errors[f.key] || early(f)))}
      </div>
      {page && !toPage && (
        <div className="fpage-nav">
          <button type="button" className="btn-o" disabled={pi === 0} onClick={() => setPi(pi - 1)}>{t("Back")}</button>
          {pi < act.length - 1 && <button type="button" className="btn-o" onClick={() => setPi(pi + 1)}>{t("Next")}</button>}
        </div>
      )}
    </div>
  );
  if (!aside) return body;
  return <div className="fs-2">{body}<FormSummary lines={summary(fields, all, (f) => isShown(f, all))} open={must.filter((f) => wrong[f.key])} all={must.length}
    onShow={(k) => { const j = act.findIndex((p) => p.key === fields.find((f) => f.key === k)?.page); if (j >= 0) setPi(j); setTimeout(() => box.current?.querySelector(`[data-field="${CSS.escape(k)}"]`)?.scrollIntoView({ block: "center" }), 40); }} /></div>;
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

/** around: everything filled in so far; fields: those beside it. Choices from a list depend on the one and fill in the other. */
export function Input({ f, v, set, ro, a = {}, around, fields }: { f: F; v: any; set: (v: any, more?: Record<string, any>) => void; ro?: boolean; a?: Aria; around?: Record<string, any>; fields?: F[] }) {
  if (f.from?.list && ["select", "multiselect", "radio"].includes(f.type)) return <ListChoice f={f} fields={fields} v={v} set={set} ro={ro} a={a} around={around} />;
  const opts = (f.options ?? []).map((o) => ({ value: String(o.value), label: o.label }));
  switch (f.type) {
    case "display":
      return <div className="display">{typeof v === "number" ? (f.decimals !== undefined || f.unit ? fieldValue(v, { ...f, type: "number" }) : money(v)) : typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v) ? fieldValue(v, { type: "date" }) : String(v ?? "-")}</div>;
    case "textarea":
      return <textarea {...a} rows={3} value={v ?? ""} disabled={ro} onChange={(e) => set(e.target.value)} />;
    case "number":
    case "money":
      return <NumberInput a={a} value={ro && typeof v === "number" && f.decimals === undefined ? fieldValue(v, { type: f.type }) : v} decimals={f.decimals} unit={f.unit} right={f.type === "money"} amount={f.type === "money"} disabled={ro} onChange={set} />;
    case "date":
      return <DateInput a={a} disabled={ro} value={v} onChange={set} {...dayRange(f, around ?? {})} />;
    case "case":
      return <CaseInput f={f} v={v} set={set} ro={ro} a={a} />;
    case "org":
      return <OrgInput v={v} set={set} ro={ro} a={a} />;
    case "user":
      return <UserInput opts={opts} v={v} set={set} ro={ro} a={a} />;
    case "select":
      return <Dropdown a={a} options={opts} value={v} onChange={set} disabled={ro} allowCustom={takesOther(f)} />;
    case "multiselect":
      return <Dropdown a={a} multiple options={opts} value={v ?? []} onChange={set} disabled={ro} allowCustom={takesOther(f)} />;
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
      return <>{f.example && !ro && <FormFiles files={[f.example]} label={t("Example")} />}<FileField value={v} onChange={set} readOnly={ro} multiple={f.max !== 1} rule={f} field={f.key} /></>;
    case "score":
      return <ScoreInput f={f} v={v} set={set} ro={ro} a={a} />;
    case "table":
      return <TableInput f={f} v={v} set={set} ro={ro} a={a} around={around} />;
    default:
      return <input {...a} disabled={ro} value={v ?? ""} onChange={(e) => set(e.target.value)} />;
  }
}

const limits = (f: F, v: number) => (!f.calc && Math.abs(v) > Number.MAX_SAFE_INTEGER ? t("The number is too long to be kept exactly") : f.min !== undefined && v < f.min ? `${t("Must be at least")} ${boxText(f.min, f.decimals)}${unitOf(f) ? ` ${f.unit}` : ""}`
  : f.max !== undefined && v > f.max ? `${t("Must be at most")} ${boxText(f.max, f.decimals)}${unitOf(f) ? ` ${f.unit}` : ""}` : undefined);

/** What is wrong with one cell of a table, in words. */
export function cellError(c: F, x: unknown, row: Record<string, any> = {}, beside: F[] = []): string | undefined {
  if (missing({ ...c, lock: undefined }, x, row)) return t("Required"); // no condition locks a column: its box can be typed in
  if (empty(x)) return;
  if (c.type === "number" || c.type === "money") return typeof x !== "number" ? t("Must be a number") : limits(c, x);
  return c.type === "table" ? tableError(c, x, row, beside) : c.type === "date" ? dayError(c, x, row, beside) : typeof x === "string" ? textError(c, x) : undefined;
}
/** What is wrong with a text, in words. */
function textError(f: F, v: string): string | undefined {
  if (f.minLen && [...v].length < f.minLen) return `${t("At least")} ${f.minLen} ${t("characters")}`;
  if (f.maxLen && [...v].length > f.maxLen) return `${t("At most")} ${f.maxLen} ${t("characters")}`;
  if (f.pattern) { try { if (!new RegExp(`^(?:${f.pattern})$`).test(v)) return t("Wrong format"); } catch { /* bad pattern: server decides */ } }
}
/** The first cell of a table that is missing or wrong, in words. */
function tableError(f: F, v: unknown, around: Record<string, any> = {}, beside: F[] = []): string | undefined {
  for (const [i, r] of (Array.isArray(v) ? v : []).entries()) for (const c of f.columns ?? []) {
    const y = cellError(c, r?.[c.key], { ...around, ...r }, [...f.columns!, ...beside]);
    if (y) return `${t("row")} ${i + 1}, ${c.label}: ${y}`;
  }
}

/** Client-side mirror of the server validation for fast feedback. */
export function validate(fields: F[], data: Record<string, any>, pages?: FormPage[], above?: Record<string, any>) {
  const all = judged(fields, data, above, pages);
  const e: Record<string, string> = {};
  const skipped = new Set((pages ?? []).filter((p) => !activePages([p], all).length).map((p) => p.key));
  for (const f of fields) {
    if ((f.page && skipped.has(f.page)) || !isShown(f, all) || f.type === "display" || asksNothing(f)) continue;
    const v = data[f.key];
    const none = empty(v);
    const say = (def: string) => (f.message ? f.message : def);
    if (f.type === "score" && (missing(f, v, all) || !none)) { const x = scoreGaps(f, v)[0]; if (x) e[f.key] = `${x.q.label}: ${lackWords(x.what)}`; }
    else if (missing(f, v, all)) e[f.key] = t("Required");
    else if (f.type === "table") { const x = tableError(f, v, all, fields); if (x) e[f.key] = x; }
    else if (!none && (f.type === "number" || f.type === "money")) {
      if (typeof v !== "number") e[f.key] = t("Must be a number");
      else if (!stood(f, v, above)) { const x = limits(f, v); if (x) e[f.key] = say(x); }
    } else if (!none && f.type === "date") {
      const x = !isLocked(f, all) && dayError(f, v, all, fields, above?.[f.key]);
      if (x) e[f.key] = say(x);
    } else if (!none && typeof v === "string") {
      const x = textError(f, v);
      if (x) e[f.key] = say(x);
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
function OrgInput({ v, set, ro, a }: { v: any; set: (v: any) => void; ro?: boolean; a?: Aria }) {
  const [opts, setOpts] = useState<{ value: string; label: string }[]>([]);
  useEffect(() => { orgOptions().then(setOpts); }, []);
  return <Dropdown a={a} options={opts} value={v} onChange={set} disabled={ro} />;
}
