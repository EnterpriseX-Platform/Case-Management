"use client";
// The settings of one connector: what is sent, how it signs in, what is kept
// of the answer. Fields of the case are chosen; other words can be typed.
import { useEffect, useRef, useState } from "react";
import type { Connector, DataFieldDef } from "@/lib/api";
import { t } from "@/lib/i18n";
import Dropdown, { type Option } from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { Field } from "@/components/ui";
import { caseFields } from "./FromSpec";

type Pairs = Record<string, string>;
const METHODS = ["GET", "POST", "PUT", "PATCH", "DELETE"].map((x) => ({ value: x, label: x }));
const AUTH = [{ value: "basic", label: "User name and password" }, { value: "oauth2", label: "Token for this program (OAuth 2 client credentials)" }];

/** Pairs in a table. The rows are kept here while somebody writes: two that are empty, or alike for a moment, are not one. */
function KV({ value, onChange, left, right, disabled, leftOf, rightOf }: { value?: Pairs; onChange: (v: Pairs) => void; left: string; right: string; disabled?: boolean; leftOf?: Option[]; rightOf?: Option[] }) {
  const [rows, setRows] = useState<[string, string][]>(() => Object.entries(value ?? {}));
  const told = useRef(value);
  useEffect(() => { if (JSON.stringify(value ?? {}) !== JSON.stringify(told.current ?? {})) { told.current = value; setRows(Object.entries(value ?? {})); } }, [value]);
  const put = (n: [string, string][]) => { setRows(n); told.current = Object.fromEntries(n.filter(([k]) => k)); onChange(told.current); };
  const cell = (i: number, at: 0 | 1, label: string, of?: Option[]) => {
    const set = (x: string) => put(rows.map((r, j) => (j !== i ? r : at ? [r[0], x] : [x, r[1]])));
    return of ? <Dropdown allowCustom options={of} value={rows[i][at]} disabled={disabled} onChange={set} a={{ "aria-label": label }} /> : <input aria-label={label} value={rows[i][at]} disabled={disabled} onChange={(x) => set(x.target.value)} />;
  };
  return (
    <table className="tbl grid-sheet acx-tbl">
      <thead><tr><th>{left}</th><th>{right}</th><th /></tr></thead>
      <tbody>
        {rows.map((_, i) => (
          <tr key={i}>
            <td data-l={left}>{cell(i, 0, left, leftOf)}</td>
            <td data-l={right}>{cell(i, 1, right, rightOf)}</td>
            <td>{!disabled && <button className="link danger" onClick={() => put(rows.filter((_, j) => j !== i))}>{t("Remove")}</button>}</td>
          </tr>
        ))}
        {!disabled && <tr><td colSpan={3}><button className="link" onClick={() => setRows([...rows, ["", ""]])}>+ {t("Add")}</button></td></tr>}
      </tbody>
    </table>
  );
}

export default function Settings({ c, data, disabled, onChange }: { c: Connector; data: DataFieldDef[]; disabled: boolean; onChange: (p: Partial<Connector>) => void }) {
  const fields = caseFields(data), sends = c.method !== "GET" && c.method !== "DELETE";
  const all = fields.map((f) => ({ value: f.key, label: f.label, hint: f.key }));
  const ours = fields.filter((f) => !f.fixed).map((f) => ({ value: f.key, label: f.label, hint: f.key }));
  const table = (key?: string) => { const f = data.find((x) => x.key === key); return f?.columns?.length ? f : undefined; };
  const cols = (f: DataFieldDef) => f.columns!.map((x) => ({ value: x.key, label: x.label || x.key, hint: x.key }));
  const rowsOf = (m: Record<string, Pairs> | undefined, k: string, v: Pairs) => { const n = { ...m, [k]: v }; if (!Object.keys(v).length) delete n[k]; return Object.keys(n).length ? n : undefined; };
  const auth = c.auth, no = c.refused;
  return (
    <>
      <section className="card">
        <div className="row3">
          <Field label={t("Name")}><input value={c.name} disabled={disabled} onChange={(x) => onChange({ name: x.target.value })} /></Field>
          <Field label={t("How often it is tried")} hint={t("Then an operator is told.")}><input inputMode="numeric" value={c.retries ?? ""} placeholder="5" disabled={disabled} onChange={(x) => onChange({ retries: Number(x.target.value) || undefined })} /></Field>
          <Field label={t("Longest wait for an answer, in seconds")} hint={t("At most 100.")}><input inputMode="numeric" value={c.timeout ?? ""} placeholder="30" disabled={disabled} onChange={(x) => onChange({ timeout: Number(x.target.value) || undefined })} /></Field>
        </div>
        <div className="row-url">
          <Dropdown options={METHODS} value={c.method} disabled={disabled} onChange={(x: string) => onChange({ method: x || "GET" })} />
          <input className="mono" aria-label={t("Address")} value={c.url} disabled={disabled} onChange={(x) => onChange({ url: x.target.value })} placeholder="https://api.example.com/orders/${caseNumber}" />
        </div>
        {c.source?.title && <p className="small muted">{t("Made from the description")} {c.source.title}{c.source.version ? `, ${t("Version")} ${c.source.version}` : ""}. {t("Everything can be changed here.")}</p>}
      </section>

      <section className="card mt"><h3>{t("Sent in the address")}</h3><KV value={c.query} onChange={(query) => onChange({ query })} left={t("Name in the other system")} right={t("Value from case")} rightOf={all} disabled={disabled} /></section>

      <section className="card mt"><h3>{t("Signing in to the other system")}</h3>
        <Field label={t("How it signs in")}><Dropdown options={AUTH.map((x) => ({ ...x, label: t(x.label) }))} value={auth?.kind} placeholder="Nothing, or a header below" disabled={disabled}
          onChange={(x: "basic" | "oauth2" | "") => onChange({ auth: x ? { ...auth, kind: x, user: auth?.user ?? "", secret: auth?.secret ?? "" } : undefined })} /></Field>
        {auth && <>
          <div className="row2">
            <Field label={t("User name or client id")}><input value={auth.user} autoComplete="off" disabled={disabled} onChange={(x) => onChange({ auth: { ...auth, user: x.target.value } })} /></Field>
            <Field label={t("Name of the secret")} hint={t("Whoever runs the server sets its value.")}><input className="mono" value={auth.secret} autoComplete="off" disabled={disabled} onChange={(x) => onChange({ auth: { ...auth, secret: x.target.value } })} /></Field>
          </div>
          {auth.kind === "oauth2" && <>
            <Field label={t("Address that gives the token")}><input className="mono" value={auth.tokenUrl ?? ""} disabled={disabled} placeholder="https://" onChange={(x) => onChange({ auth: { ...auth, tokenUrl: x.target.value } })} /></Field>
            <Field label={t("Rights asked for, if the other system names any")}><input className="mono" value={auth.scope ?? ""} disabled={disabled} onChange={(x) => onChange({ auth: { ...auth, scope: x.target.value || undefined } })} /></Field>
            <Toggle on={!!auth.inBody} disabled={disabled} set={(x) => onChange({ auth: { ...auth, inBody: x || undefined } })} label={t("Send the client id and secret in the form, not in the header")} />
          </>}
        </>}
      </section>

      <section className="card mt"><h3>{t("Headers")}</h3><KV value={c.headers} onChange={(headers) => onChange({ headers })} left={t("Header")} right={t("Value")} disabled={disabled} />
        <div className="small muted mono">Authorization = Bearer ${"{"}secret:ERP_TOKEN{"}"}</div></section>

      {sends && <section className="card mt"><h3>{t("Request body")}</h3>
        <Toggle on={!!c.form} disabled={disabled} set={(x) => onChange({ form: x || undefined, nest: x ? undefined : c.nest })} label={t("Send it like a web form")} />
        {!c.form && <Toggle on={!!c.nest} disabled={disabled} set={(x) => onChange({ nest: x || undefined })} label={t("A dot in a name leads one level down; empty values are left out")} />}
        <KV value={c.body} onChange={(body) => onChange({ body })} left={t("Name in the other system")} right={t("Value from case")} rightOf={all} disabled={disabled} />
        {Object.entries(c.body ?? {}).map(([k, v]) => { const f = table(v); return f && (
          <div key={k} className="mt"><h4>{t("Columns of")} {f.label} ({k})</h4><KV value={c.bodyRows?.[k]} onChange={(r) => onChange({ bodyRows: rowsOf(c.bodyRows, k, r) })} left={t("Name in the other system")} right={t("Column")} rightOf={cols(f)} disabled={disabled} /></div>); })}
      </section>}

      <section className="card mt"><h3>{t("What is kept of the answer")}</h3>
        <KV value={c.response} onChange={(response) => onChange({ response })} left={t("Case field")} right={t("Place in the answer")} leftOf={ours} disabled={disabled} />
        {Object.keys(c.response ?? {}).map((k) => { const f = table(k); return f && (
          <div key={k} className="mt"><h4>{t("Columns of")} {f.label}</h4><KV value={c.rows?.[k]} onChange={(r) => onChange({ rows: rowsOf(c.rows, k, r) })} left={t("Column")} right={t("Place in the row")} leftOf={cols(f)} disabled={disabled} /></div>); })}
      </section>

      <section className="card mt"><h3>{t("When the other system says no")}</h3>
        <Field label={t("Yes/no field that says whether it agreed")} hint={no ? t("The case goes on. Ask this field in the condition of the next step.") : t("Without a field the case stops at this step and an operator is told.")}>
          <Dropdown options={ours.filter((o) => data.find((f) => f.key === o.value)?.type === "boolean")} value={no?.field} placeholder="None" disabled={disabled} onChange={(x: string) => onChange({ refused: x ? { ...no, field: x } : undefined })} /></Field>
        {no && <KV value={no.answer} onChange={(answer) => onChange({ refused: { ...no, answer } })} left={t("Case field")} right={t("Place in the answer that says no")} leftOf={ours} disabled={disabled} />}
        {no && <p className="small muted">{t("A no is the answer 400, 404, 409, 410 or 422. Other failures are tried again.")}</p>}
      </section>
    </>
  );
}
