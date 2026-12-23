"use client";
// How another system calls this app: made by the server from the app itself,
// so it is never behind the forms. Here in words; as a file (OpenAPI) for the
// people who build the other side.
import { useState } from "react";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { curl, example, fieldRows, follow, limits, otherCalls, SECRET, type Doc, type DocStep, type DocType, type FieldRow } from "@/lib/apidoc";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err, Field } from "@/components/ui";
import type { Shared } from "./page";

export function ApiTab({ d, c, open }: Shared & { open: (tab: string) => void }) {
  const live = !!d.live;
  const [draft, setDraft] = useState(!live);
  const [as, setAs] = useState<string[]>([]);
  const [at, setAt] = useState<string>();
  const [e, setE] = useState("");
  const q = new URLSearchParams({ ...(draft && { draft: "1" }), ...(as.length && { roles: as.join(",") }) }).toString();
  const url = `/api/apps/${d.key}/openapi.json`;
  const { data: doc, error } = useLoad(() => api.get<Doc>(q ? `${url}?${q}` : url), [url, q, d.rev]);
  const types = doc?.["x-case-types"] ?? [], twice = new Set(types.filter((x, i) => types.some((y, j) => j !== i && y.key === x.key)).map((x) => x.key));
  const id = (x: DocType) => `${x.key}/${x.version}`, type = types.find((x) => id(x) === at) ?? types[0];
  return <>
    <section className="card">
      <h3>{t("Connect other systems")}</h3>
      <p>{t("This is what another system can call in this app and what it has to send. It is made from the forms and flows of the app: when a new release changes a form, it changes too.")}</p>
      <div className="row2">
        <Field label={t("Describe")}><Dropdown value={draft ? "draft" : "live"} options={[...(live ? [{ value: "live", label: t("What people use now") }] : []), { value: "draft", label: t("The draft") }]} onChange={(v) => setDraft(v === "draft")} /></Field>
        <Field label={t("As a system with these roles")}><Dropdown multiple placeholder="Everything in the app" value={as} options={(c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }))} onChange={setAs} /></Field>
      </div>
      {draft && <p className="small muted">{t("The draft answers nobody yet. Publish it before the other system calls it.")}</p>}
      <Err e={error || e} />
      {doc && <><button className="btn" onClick={() => { setE(""); api.download(`${url}?${q}${q && "&"}download=1`).catch((x) => setE(x.message)); }}>{t("Download the description")}</button>
        <p className="small muted">{t("One file (OpenAPI, JSON) for whoever builds the other system. Common programs read it.")}</p></>}
    </section>
    {doc && <>
      <section className="card">
        <h3>{t("How it goes")}</h3>
        <ol className="ac-steps">
          <li>{t("The owner of the app adds the system and gives it roles. The secret is shown once.")} {d.mayOwn && <button className="link" onClick={() => open("access")}>{t("Add a system")}</button>}</li>
          <li>{t("The system opens a case.")}</li>
          <li>{t("It reads the case, finds the step that waits, and sends the form of that step.")}</li>
          <li>{t("It hears of what follows by itself (webhook), or reads the case again.")}</li>
        </ol>
        <p>{t("Address")}</p><Code text={doc.servers[0].url} />
        <p className="small muted">{t("The secret goes with every call. In the examples it stands as")} <code>{SECRET}</code></p>
      </section>
      <section className="card">
        <h3>{t("Case types")}</h3>
        {!type ? <div className="wq-empty">{as.length ? t("These roles reach no case type of the app.") : t("The app has no case types yet.")} <button className="link" onClick={() => open(as.length ? "roles" : "parts")}>{as.length ? t("Look at the roles") : t("Add a micro app")}</button></div> : <>
          {types.length > 1 && <Field label={t("Case type")}><Dropdown value={id(type)} options={types.map((x) => ({ value: id(x), label: twice.has(x.key) ? `${x.name} (${t("version")} ${x.version})` : x.name }))} onChange={(v) => v && setAt(v)} /></Field>}
          <TypeCalls key={id(type) + q} doc={doc} x={type} system={as.length > 0} />
        </>}
      </section>
      <section className="card"><h3>{t("Other calls")}</h3>
        <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("What it does")}</th><th>{t("Call")}</th></tr></thead><tbody>{otherCalls(doc).map((x) => <tr key={x.method + x.path}><td>{t(x.op.summary)}</td><td className="mono wrap">{x.method} {x.path}</td></tr>)}</tbody></table></div>
      </section>
      <Hooks doc={doc} />
    </>}
  </>;
}

function Code({ text }: { text: string }) {
  const [ok, setOk] = useState(false);
  return <div className="api-ex"><pre className="code" tabIndex={0}>{text}</pre><button className="btn-s" onClick={() => navigator.clipboard?.writeText(text).then(() => setOk(true)).catch(() => {})}>{t(ok ? "Copied" : "Copy")}</button></div>;
}

function TypeCalls({ doc, x, system }: { doc: Doc; x: DocType; system: boolean }) {
  const first = x.steps?.find((s) => s.first);
  return <>
    <details open><summary>{t("Open a case")}</summary>
      {x.open ? <>
        <p className="small muted">{t("What is known already can go along. The form of the first step is checked when that step is sent.")}{first && ` ${t("First step")}: ${first.name}`}</p>
        <Fields rows={fieldRows(doc, follow(doc, x.open)?.properties?.vars)} opening />
        <Code text={curl(doc, "POST", "/cases", example(doc, "/cases", x.open) ?? { processKey: x.key })} />
      </> : <p>{t("These roles do not open cases of this type.")}</p>}</details>
    {x.steps?.map((s) => <Step key={s.node} doc={doc} s={s} system={system} />)}
    {!!x.messages?.length && <details><summary>{t("Messages the flow waits for")}</summary><p className="small muted">{t("Another system sends the message, signed with the secret an administrator agreed with it. The case goes on by itself.")}</p>
      <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Step")}</th><th>{t("Call")}</th></tr></thead><tbody>{x.messages.map((m) => <tr key={m.name + m.step}><td>{m.step}</td><td className="mono wrap">POST /inbound/{encodeURIComponent(m.name)}</td></tr>)}</tbody></table></div></details>}
  </>;
}

const CLOSED: Record<string, string> = { people: "People do this step. The system waits for it.", confirm: "Whoever does this step proves who they are, so no system can do it." };

function Step({ doc, s, system }: { doc: Doc; s: DocStep; system: boolean }) {
  const schema = follow(doc, s.answer), sample = example(doc, "/work/{id}/complete", s.answer);
  return <details><summary>{t("Step")}: {s.name}{s.role && <span className="small muted"> {t("by")} {s.role}</span>}</summary>
    {s.closed && <p>{t(CLOSED[s.closed] ?? CLOSED.people)}</p>}
    {schema && !(system && s.closed) && <>
      <Fields rows={fieldRows(doc, schema)} />
      {schema.description && <p className="small muted">{schema.description}</p>}
      {!!s.outcomes?.length && <p>{t("Decision of the step")}: {s.outcomes.map((o, i) => <span key={i}>{i > 0 && ", "}<code>{o.field}: {String(o.value)}</code> {t(o.name)}</span>)}</p>}
      {!!s.sendBack?.length && <p className="small muted">{t("Can be sent back to")}: {s.sendBack.map((b) => b.name).join(", ")}</p>}
      {sample === undefined ? <p className="small muted">{t("No example: one of the answers has a pattern of its own.")}</p> : <Code text={curl(doc, "POST", "/work/{id}/complete", sample).replace("{id}", "$WORK_ID")} />}
    </>}
  </details>;
}

const KINDS: Record<string, string> = {
  text: "Text", textarea: "Text", number: "Number", money: "Number", date: "Date, such as 2027-01-31", select: "One of the choices", radio: "One of the choices", multiselect: "List of choices", checkbox: "true or false", consent: "true or false",
  decision: "true or false", file: "What sending the file answered", table: "List of rows", list: "List", user: "Id of a person", org: "Code of a unit", case: "Number of a case", score: "List of answers", points: "Points for each criterion",
};
const OPS: Record<string, string> = { eq: "is", ne: "is not", gt: "is more than", gte: "is at least", lt: "is less than", lte: "is at most", empty: "is empty", filled: "is filled in", has: "contains" };

function Fields({ rows, opening }: { rows: FieldRow[]; opening?: boolean }) {
  if (!rows.length) return <p className="small muted">{t("Nothing is asked.")}</p>;
  return <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Question")}</th><th>{t("Name to send")}</th><th>{t("Value")}</th>{!opening && <th>{t("Required")}</th>}</tr></thead><tbody>{rows.map((r) => {
    const w = r.s["x-when"], when = w?.rules.map((x) => `${x.field} ${t(OPS[x.op] ?? x.op)} ${x.value ?? ""}`.trim()).join(` ${t(w.any ? "or" : "and")} `);
    const items = r.s.items, choices = r.s["x-choices"] ?? items?.["x-choices"], lim = limits(r.s);
    return <tr key={r.path}><td style={r.depth ? { paddingInlineStart: 16 + 20 * r.depth } : undefined}>{r.label}{r.s["x-help"] && <div className="small muted">{r.s["x-help"]}</div>}</td><td className="mono">{r.key}</td>
      <td>{t(KINDS[r.kind] ?? "Text")}{lim && <div className="small muted">{lim}</div>}{!!choices?.length && <div className="small muted">{choices.slice(0, 8).map((o) => (o.label && o.label !== o.value ? `${o.value} = ${o.label}` : o.value)).join(", ")}{choices.length > 8 && ` ${t("and")} ${choices.length - 8} ${t("more")}`}</div>}</td>
      {!opening && <td>{r.need === "yes" ? t("Yes") : r.need === "sometimes" ? <>{t("Sometimes")}{when && <div className="small muted">{t("when")} {when}</div>}</> : t("No")}</td>}</tr>;
  })}</tbody></table></div>;
}

function Hooks({ doc }: { doc: Doc }) {
  return <section className="card"><h3>{t("What the app tells other systems")}</h3>
    <p>{t("An administrator enters the address of the other system under Integrations and chooses which of these it hears of.")}</p>
    <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("When")}</th><th>{t("Name")}</th></tr></thead><tbody>{Object.entries(doc.webhooks).map(([k, x]) => <tr key={k}><td>{t(x.post.summary)}</td><td className="mono wrap">{k}</td></tr>)}</tbody></table></div>
    <details><summary>{t("Check that a message is genuine")}</summary><ol className="ac-steps"><li>{t("Join the header X-CM-Timestamp, a full stop and the body as it came.")}</li><li>{t("Work out HMAC-SHA256 of that with the secret of the webhook, in hex, and put sha256= before it.")}</li><li>{t("It has to be the same as the header X-CM-Signature. Refuse it when the time is more than 5 minutes old.")}</li><li>{t("The same message can come twice: drop one whose X-CM-Delivery was handled already.")}</li></ol></details>
  </section>;
}
