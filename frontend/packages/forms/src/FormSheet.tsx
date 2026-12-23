"use client";
// A form on paper: its own sections, questions and tables, filled in or left
// blank to write on, with lines to sign. Printed (or saved as PDF) through the
// browser, like letters.
import type { Field as F, Form, SignLine } from "@lowcode/core/types";
import { dt, fieldValue } from "@lowcode/core/format";
import { t } from "@lowcode/core/i18n";
import { useOrgNames } from "@lowcode/core/orgs";
import { usePeople } from "@lowcode/core/people";
import { usePurposes } from "@lowcode/core/purposes";
import { startRows } from "./rows";
import { SCORE_COLUMNS } from "./score";
import { tx } from "@lowcode/core/text";
import { host } from "@lowcode/core/host";
import Dropdown from "@lowcode/ui/Dropdown";
import Picture from "@lowcode/ui/Picture";
import { activePages, isShown } from "./FormRenderer";
import { isPerson, RoTable } from "./ReadOnlyForm";
import RichText from "@lowcode/ui/RichText";
import { ScoreResult } from "./ScoreInput";

const filled = (v: unknown) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && !v.length);
const Tick = ({ on, children }: { on: boolean; children: React.ReactNode }) => <span className="fp-c"><svg viewBox="0 0 14 14" width="13" height="13" fill="none" stroke="currentColor" role="img" aria-label={t(on ? "chosen" : "not chosen")}><path d={on ? "M1.5 1.5h11v11h-11zM4 7.2l2.2 2.2L10.3 5" : "M1.5 1.5h11v11h-11z"} /></svg> {children}</span>;
const Line = ({ n = 1 }: { n?: number }) => <>{Array.from({ length: n }, (_, i) => <span key={i} className="fp-line" />)}</>;

/** What was answered; choices are ticked, and a blank form has lines to write on. */
function Answer({ f, v, blank }: { f: F; v: any; blank: boolean }) {
  const agreed = usePurposes()?.find((p) => p.key === f.purpose);
  if (f.type === "consent") return <>{(tx(agreed?.text) || tx(agreed?.name)) && <p className="fp-p">{tx(agreed?.text) || tx(agreed?.name)}</p>}<Tick on={v === true}>{t("I agree")}</Tick><Tick on={v === false}>{t("I do not agree")}</Tick></>;
  if (f.type === "checkbox") return <Tick on={!!v}>{t("Yes")}</Tick>;
  const many = Array.isArray(v) ? v.map(String) : filled(v) ? [String(v)] : [];
  if (f.options?.length && (f.type === "radio" || f.type === "multiselect" || (blank && f.options.length <= 12))) {
    const own = many.filter((x) => !f.options!.some((o) => String(o.value) === x));
    return <>{f.options.map((o) => <Tick key={o.value} on={many.includes(String(o.value))}>{o.label}</Tick>)}{own.map((x) => <Tick key={x} on>{x}</Tick>)}</>;
  }
  if (f.type === "table") return <Rows f={f} rows={Array.isArray(v) ? v : blank ? startRows(f) ?? [] : []} blank={blank} />;
  if (f.type === "score") return blank ? <ol className="fp-q">{(f.questions ?? []).map((q) => <li key={q.key}>{q.label}<div>{q.options.map((o) => <Tick key={o.value} on={false}>{o.label} ({o.points})</Tick>)}</div>{q.options.some((o) => o.detail) && <Line n={2} />}</li>)}</ol>
    : <><RoTable flat f={{ rowNo: true, columns: SCORE_COLUMNS.map((c) => ({ ...c, label: t(c.label) })) }} rows={Array.isArray(v) ? v : []} /><ScoreResult f={f} v={v} /></>;
  if (!filled(v)) return blank ? <Line n={f.type === "textarea" ? 4 : 1} /> : <>-</>;
  return <span className="fp-v">{fieldValue(v, f)}</span>;
}

/** A table: with empty rows to write on when the form is blank. */
function Rows({ f, rows, blank }: { f: F; rows: Record<string, any>[]; blank: boolean }) {
  if (!blank) return rows.length ? <RoTable flat f={f} rows={rows} /> : <>-</>;
  const cols = f.columns ?? [], lines = f.fixedRows ? rows : [...rows, ...Array.from({ length: Math.max(2, 5 - rows.length) }, () => ({} as Record<string, any>))];
  return <table className="tbl ro-tbl"><thead><tr>{f.rowNo && <th>{t("No.")}</th>}{cols.map((c) => <th key={c.key}>{c.label}{c.unit ? ` (${c.unit})` : ""}</th>)}</tr></thead>
    <tbody>{lines.map((r, i) => <tr key={i}>{f.rowNo && <td>{i + 1}</td>}{cols.map((c) => <td key={c.key}>{filled(r[c.key]) ? fieldValue(r[c.key], { ...c, unit: undefined }) : "\u00a0"}</td>)}</tr>)}
      {cols.some((c) => c.total) && <tr>{f.rowNo && <td />}{cols.map((c, i) => <td key={c.key}>{i === 0 ? <b>{t("Total")}</b> : "\u00a0"}</td>)}</tr>}</tbody></table>;
}

export default function FormSheet({ form, data = {}, blank, draft, number, title, sent }: {
  form: Pick<Form, "name" | "schema">; data?: Record<string, any>; /** nothing filled in: to write on */ blank?: boolean; /** not sent yet */ draft?: boolean;
  number?: string; title?: string; sent?: { at: string; by?: string };
}) {
  const { fields, sign } = form.schema, pages = form.schema.pages?.length ? form.schema.pages : [{ key: "", title: "" }];
  useOrgNames(); usePeople(fields.some(isPerson));
  const brand = host().useBrand?.() ?? {}, first = pages[0].key;
  const shown = blank ? pages : activePages(pages, data);
  return <article className={"lt-sheet fp" + (draft ? " fp-d" : "")}>
    {draft && <div className="fp-draft" aria-hidden>{Array.from({ length: 40 }, (_, i) => <span key={i}>{t("DRAFT")}</span>)}</div>}
    <header className="fp-h">
      {brand.logo && <img src={brand.logo} alt="" />}
      <div><div className="fp-org">{brand.name ?? ""}</div><h1>{form.name}</h1>
        {(number || title) && <p>{[number, title].filter(Boolean).join(", ")}</p>}
        {sent && <p>{t("Sent on")} {dt(sent.at)}{sent.by ? `, ${sent.by}` : ""}</p>}
        {draft && <p><b>{t("Draft: not sent yet")}</b></p>}</div>
    </header>
    {shown.map((p) => { const own = fields.filter((f) => (f.page ?? first) === p.key && (blank || isShown(f, data))); return own.length ? <section key={p.key}>
      {shown.length > 1 && <h2>{p.title}</h2>}
      <div className="fp-g">{own.map((f) => f.type === "section" ? <div key={f.key} className="fp-s"><h3>{f.label}</h3>{f.help && <p>{f.help}</p>}</div>
        : f.type === "note" ? <div key={f.key} className="fp-s">{f.text && <RichText text={f.text} />}<Picture file={f.image} alt={f.alt} /></div>
        : <div key={f.key} className="fp-f" style={{ gridColumn: `span ${["table", "score", "file", "consent"].includes(f.type) ? 12 : f.width || 12}` }}><div className="fp-l">{f.label}</div><div className="fp-a"><Answer f={f} v={data[f.key]} blank={!!blank} /></div></div>)}</div>
    </section> : null; })}
    {!!sign?.length && <div className="fp-signs">{sign.map((x, i) => { const f = fields.find((y) => y.key === x.field), v = f && !blank ? data[f.key] : undefined; return <div key={i}>
      <p>{t("Signed")} <span className="fp-dots" /></p><p>( {filled(v) ? fieldValue(v, f) : <span className="fp-dots" />} )</p><p>{x.label}</p><p>{t("Date")} <span className="fp-dots short" /></p></div>; })}</div>}
  </article>;
}

/** The lines to sign, set in the form builder. */
export function SignProps({ sign, fields, onChange }: { sign?: SignLine[]; fields: F[]; onChange: (s?: SignLine[]) => void }) {
  const xs = sign ?? [], names = fields.filter((f) => ["text", "user"].includes(f.type));
  const put = (n: SignLine[]) => onChange(n.length ? n : undefined);
  return <div className="fb-prop"><span>{t("Lines to sign on paper")}</span><div className="fb-rows">
    {xs.map((x, i) => <div key={i} className="fp-set">
      <input aria-label={t("Who signs")} placeholder={t("e.g. Requester")} maxLength={200} value={x.label} onChange={(e) => put(xs.map((y, j) => (j === i ? { ...y, label: e.target.value } : y)))} />
      <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${x.label}`} onClick={() => put(xs.filter((_, j) => j !== i))}>×</button>
      <Dropdown options={[{ value: "", label: t("Name written by hand") }, ...names.map((f) => ({ value: f.key, label: `${t("Name from")}: ${f.label}` }))]} value={names.some((f) => f.key === x.field) ? x.field : ""} onChange={(v) => put(xs.map((y, j) => (j === i ? { ...y, field: v || undefined } : y)))} />
    </div>)}
    <button type="button" className="link" disabled={xs.length >= 12} onClick={() => put([...xs, { label: "" }])}>+ {t("Add a line to sign")}</button>
  </div></div>;
}
