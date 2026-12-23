"use client";
// A connector out of the API description another system gives out: read it,
// choose the operation, say which field of the case goes where. What comes out
// is the same connector somebody could have written by hand.
import { useMemo, useState } from "react";
import { api, Connector, DataFieldDef } from "@/lib/api";
import { t } from "@/lib/i18n";
import { begin, CaseField, connectorOf, fits, lacks, Lack, Match, may, search, sendId, sent, Source, Spec, SpecField, SpecOp, suggestRows } from "@/lib/specmatch";
import Dropdown from "@lowcode/ui/Dropdown";
import DropZone from "@lowcode/ui/DropZone";
import { Err, Field } from "@/components/ui";

const SHOWN = 100;
/** What the system itself knows of every case. */
export const systemFields = (): CaseField[] => [{ key: "caseNumber", label: t("Case number"), type: "text", fixed: true }, { key: "fiscalYear", label: t("Fiscal year"), type: "number", fixed: true }];
export const caseFields = (data: DataFieldDef[]): CaseField[] => [...data.map((f) => ({ key: f.key, label: f.label || f.key, type: f.type, columns: f.columns, fixed: !!f.calc })), ...systemFields()];

const FIXED = "=";
const KINDS: Record<string, string> = { string: "Text", number: "Number", integer: "Number", boolean: "Yes or no", list: "List", object: "Group" };

function Theirs({ f }: { f: SpecField }) {
  return <>
    <div>{f.label || f.path}{f.required && <span className="muted">, {t("needed")}</span>}</div>
    <div className="small muted">{f.label ? `${f.path}, ` : ""}{t(KINDS[f.type] ?? "Text")}{f.enum?.length ? `: ${f.enum.slice(0, 6).join(", ")}${f.enum.length > 6 ? "…" : ""}` : ""}</div>
  </>;
}

/** Where one value that is sent comes from. */
function Send({ f, value, fields, onChange }: { f: SpecField; value?: Source; fields: CaseField[]; onChange: (s?: Source) => void }) {
  const ok = fields.filter((c) => may(f.type, c.type));
  const cur = value?.fixed !== undefined ? FIXED : value?.field ?? "";
  const other = fields.find((c) => c.key === value?.field);
  return <>
    <Dropdown value={cur} placeholder="Not sent" options={[...ok.map((c) => ({ value: c.key, label: c.label, hint: c.key })), { value: FIXED, label: t("Always the same value") }]}
      onChange={(x: string) => onChange(!x ? undefined : x === FIXED ? { fixed: f.enum?.[0] ?? "" } : { field: x, ...(f.items?.length ? { rows: suggestRows(f, fields, x) } : {}) })} />
    {cur === FIXED && (f.enum?.length ? <Dropdown options={f.enum.map((x) => ({ value: x, label: x }))} value={value!.fixed} onChange={(x: string) => onChange({ fixed: x })} />
      : <input aria-label={t("Always the same value")} value={value!.fixed} placeholder={f.type === "list" ? t("Several with commas between them") : undefined} onChange={(e) => onChange({ fixed: e.target.value })} />)}
    {other && f.type !== "list" && !fits(f.type, other.type) && <div className="small muted">{t("The value is turned into what the other system wants when it is sent.")}</div>}
    {other && !!f.items?.length && <Rows theirs={f.items} ours={other.columns ?? []} rows={value?.rows ?? {}} onChange={(rows) => onChange({ field: other.key, rows })} empty="Not sent" />}
  </>;
}

/** The columns of a table, theirs beside ours; rows: name in their list → our column. */
function Rows({ theirs, ours, rows, onChange, empty }: { theirs: SpecField[]; ours: { key: string; label: string; type: string }[]; rows: Record<string, string>; onChange: (r: Record<string, string>) => void; empty: string }) {
  return (
    <div className="mt">
      {theirs.map((x) => (
        <Field key={x.path} label={(x.label || x.path) + (x.required ? `, ${t("needed")}` : "")}>
          <Dropdown value={rows[x.path] ?? ""} placeholder={empty} options={ours.filter((c) => may(x.type, c.type)).map((c) => ({ value: c.key, label: c.label || c.key }))} onChange={(v: string) => onChange({ ...rows, [x.path]: v })} />
        </Field>))}
    </div>
  );
}

const turn = (m: Record<string, string> = {}) => Object.fromEntries(Object.entries(m).filter(([, v]) => v).map(([a, b]) => [b, a]));
const lackText = (l: Lack) => l.what === "base" ? t("Write the address of the other system.") : l.what === "secret" ? t("Give the secret a name: Latin letters, digits and single underscores.") : l.what === "user" ? t("Write the user name or client id for signing in.")
  : l.what === "token" ? t("Write the address that gives the token.") : `${t("The other system needs this value")}: ${l.name}`;

export default function FromSpec({ data, newKey, onDone, onCancel }: { data: DataFieldDef[]; newKey: string; onDone: (c: Connector) => void; onCancel: () => void }) {
  const [raw, setRaw] = useState("");
  const [spec, setSpec] = useState<Spec>();
  const [q, setQ] = useState("");
  const [op, setOp] = useState<SpecOp>();
  const [m, setM] = useState<Match>();
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState<string>();
  const fields = useMemo(() => caseFields(data), [data]);
  const ask = (text: string, operation?: string) => api.post<Spec>("/api/connectors/from-spec", { text, operation });
  const read = async (text: string) => {
    setBusy(true); setE(undefined);
    try { setSpec(await ask(text)); setRaw(text); } catch (x: any) { setE(x.message); }
    setBusy(false);
  };
  const choose = async (o: SpecOp) => {
    setE(undefined);
    try {
      const whole = o.cut ? (await ask(raw, o.id)).operations[0] ?? o : o; // the long list leaves fields out
      setOp(whole); setM(begin(spec!, whole, fields)); window.scrollTo(0, 0);
    } catch (x: any) { setE(x.message); }
  };

  if (!spec) return (
    <section className="card narrow">
      <h3>{t("Take from an API description")}</h3>
      <p className="muted">{t("Ask the other system for its API description (OpenAPI 3 or Swagger 2.0, as a JSON file). Nothing is called while it is read.")}</p>
      <Err e={e} />
      <DropZone accept=".json" onFiles={(f) => { if (f[0].size > 5 << 20) setE(t("The file is larger than 5 MB")); else void f[0].text().then(read); }} />
      <Field label={t("Or paste its text")}><textarea className="mono" rows={8} value={raw} onChange={(x) => setRaw(x.target.value)} /></Field>
      <div className="actions"><button className="btn" disabled={busy || !raw.trim()} onClick={() => read(raw)}>{t("Read the description")}</button><button className="btn-o" onClick={onCancel}>{t("Cancel")}</button></div>
    </section>
  );

  if (!op || !m) {
    const found = search(spec.operations, q);
    return (
      <section className="card">
        <h3>{spec.title || t("API description")}</h3>
        <p className="muted small">{spec.format}{spec.version ? `, ${t("Version")} ${spec.version}` : ""}</p>
        <Err e={e} />
        <Field label={t("Which operation is called?")}><input type="search" value={q} onChange={(x) => setQ(x.target.value)} placeholder={t("Search by name or address")} /></Field>
        <table className="tbl acx-tbl">
          <thead><tr><th>{t("Operation")}</th><th>{t("Group")}</th><th>{t("Address")}</th></tr></thead>
          <tbody>{found.slice(0, SHOWN).map((o) => (
            <tr key={o.id}>
              <td><button className="link" onClick={() => choose(o)}>{o.name}</button>{o.old && <div className="small muted">{t("The other system will take this one away")}</div>}{o.cannot && <div className="small muted">{t("It wants a kind of content that cannot be sent from here")}: {o.cannot}</div>}</td>
              <td data-l={t("Group")}>{o.group}</td><td data-l={t("Address")} className="mono small" style={{ overflowWrap: "anywhere" }}>{o.method} {o.path}</td>
            </tr>))}</tbody>
        </table>
        {!found.length && <p className="muted">{t("No operation has these words.")}</p>}
        {found.length > SHOWN && <p className="muted small">{t("Only the first 100 are shown. Search to find others.")}</p>}
        {!!spec.leftOut && <p className="muted small">{spec.leftOut} {t("operations are left out because they cannot be called from here.")}</p>}
        <div className="bar"><button className="btn-o" onClick={() => { setSpec(undefined); setE(undefined); }}>{t("Another description")}</button><button className="link" onClick={onCancel}>{t("Cancel")}</button></div>
      </section>
    );
  }

  const set = (p: Partial<Match>) => setM({ ...m, ...p });
  const missing = lacks(op, m), stops = missing.some((x) => x.stops) || !!op.cannot;
  const open = fields.filter((c) => !c.fixed);
  const taken = new Set([...Object.values(m.keep).map((x) => x.field), m.agreed, ...Object.values(m.why)].filter(Boolean));
  const into = (type: string, now?: string) => open.filter((c) => (c.key === now || !taken.has(c.key)) && may(type, c.type)).map((c) => ({ value: c.key, label: c.label, hint: c.key }));
  const signs = op.auth.some((a) => a.kind === "basic" || a.kind === "oauth2");
  return (
    <div>
      <section className="card">
        <h3>{op.name}</h3>
        <p className="muted small mono" style={{ overflowWrap: "anywhere" }}>{op.method} {op.path}</p>
        <Err e={e} />
        {op.cannot && <div className="err">{t("It wants a kind of content that cannot be sent from here")}: {op.cannot}</div>}
        {op.cut && <p className="muted small">{t("The operation has more fields than are shown here. Add the others by hand afterwards.")}</p>}
        <Field label={t("Address of the other system")} hint={op.server ? undefined : t("The description does not say it. Ask who runs the other system.")}><input className="mono" value={m.base} placeholder="https://" onChange={(x) => set({ base: x.target.value })} /></Field>
      </section>

      <section className="card mt">
        <h3>{t("What is sent")}</h3>
        {!sent(op).length ? <p className="muted">{t("This operation asks for nothing.")}</p> : (
          <table className="tbl acx-tbl">
            <thead><tr><th style={{ width: "45%" }}>{t("The other system asks for")}</th><th>{t("It comes from")}</th></tr></thead>
            <tbody>{sent(op).map((f) => { const id = sendId(f); return (
              <tr key={id}><td><Theirs f={f} /></td><td data-l={t("It comes from")}><Send f={f} fields={fields} value={m.send[id]} onChange={(s) => { const send = { ...m.send }; if (s) send[id] = s; else delete send[id]; set({ send }); }} /></td></tr>); })}</tbody>
          </table>)}
      </section>

      <section className="card mt">
        <h3>{t("What is kept of the answer")}</h3>
        {!op.answer.length ? <p className="muted">{t("The description does not say what is answered. Try the call afterwards, then add what is kept by hand.")}</p> : (
          <table className="tbl acx-tbl">
            <thead><tr><th style={{ width: "45%" }}>{t("The other system answers")}</th><th>{t("It is kept in")}</th></tr></thead>
            <tbody>{op.answer.map((f) => { const to = m.keep[f.path], c = open.find((x) => x.key === to?.field); return (
              <tr key={f.path}><td><Theirs f={f.path === "$" ? { ...f, label: f.label || t("The whole answer") } : f} /></td><td data-l={t("It is kept in")}>
                <Dropdown value={to?.field ?? ""} placeholder="Not kept" options={into(f.type, to?.field)} onChange={(x: string) => { const keep = { ...m.keep }; if (x) keep[f.path] = { field: x, ...(f.items?.length ? { rows: turn(suggestRows(f, open, x)) } : {}) }; else delete keep[f.path]; set({ keep }); }} />
                {c && !!f.items?.length && <Rows theirs={f.items} ours={c.columns ?? []} rows={turn(to!.rows)} empty="Not kept" onChange={(r) => set({ keep: { ...m.keep, [f.path]: { field: c.key, rows: turn(r) } } })} />}
              </td></tr>); })}</tbody>
          </table>)}
      </section>

      <section className="card mt">
        <h3>{t("When the other system says no")}</h3>
        <Field label={t("Yes/no field that says whether it agreed")} hint={m.agreed ? t("The case goes on. Ask this field in the condition of the next step.") : t("Without a field the case stops at this step and an operator is told.")}>
          <Dropdown value={m.agreed ?? ""} placeholder="None" options={into("boolean", m.agreed).filter((x) => open.find((c) => c.key === x.value)?.type === "boolean")} onChange={(x: string) => set({ agreed: x || undefined, ...(x ? {} : { why: {} }) })} /></Field>
        {m.agreed && (op.errors ?? []).filter((f) => f.type !== "list" && f.type !== "object").map((f) => (
          <Field key={f.path} label={`${t("Keep of its reason")}: ${f.label || f.path}`}><Dropdown value={m.why[f.path] ?? ""} placeholder="Not kept" options={into(f.type, m.why[f.path])} onChange={(x: string) => set({ why: { ...m.why, [f.path]: x } })} /></Field>))}
      </section>

      {op.auth.length > 0 && <section className="card mt">
        <h3>{t("Signing in to the other system")}</h3>
        <p className="muted small">{t("Only the name of the secret stands here. Whoever runs the server sets its value.")}</p>
        {signs && <Field label={t("User name or client id")}><input value={m.user} autoComplete="off" onChange={(x) => set({ user: x.target.value })} /></Field>}
        {op.auth.map((a, i) => a.kind === "other" ? <p key={i} className="err">{t("The other system wants a way of signing in that cannot be set up here")}: {a.name}</p> : (
          <div key={i}>
            <Field label={t(a.kind === "key" ? "Name of the secret with the key" : a.kind === "bearer" ? "Name of the secret with the token" : a.kind === "basic" ? "Name of the secret with the password" : "Name of the client's secret")} hint={a.name}>
              <input className="mono" value={m.secrets[i] ?? ""} autoComplete="off" onChange={(x) => set({ secrets: { ...m.secrets, [i]: x.target.value } })} /></Field>
            {a.kind === "oauth2" && <Field label={t("Address that gives the token")}><input className="mono" value={m.tokenUrl} onChange={(x) => set({ tokenUrl: x.target.value })} /></Field>}
          </div>))}
      </section>}

      {missing.length > 0 && <section className="card mt" aria-live="polite"><h3>{t("Still missing")}</h3><ul>{missing.map((x, i) => <li key={i}>{lackText(x)}</li>)}</ul></section>}
      <div className="actions mt">
        <button className="btn" disabled={stops} onClick={() => onDone(connectorOf(spec, op, m, fields, newKey))}>{t("Make the integration")}</button>
        <button className="btn-o" onClick={() => { setOp(undefined); setM(undefined); }}>{t("Another operation")}</button>
        <button className="link" onClick={onCancel}>{t("Cancel")}</button>
      </div>
    </div>
  );
}
