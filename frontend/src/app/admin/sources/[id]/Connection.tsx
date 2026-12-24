"use client";
// Where a system stands and how we sign in there. "Save and test" does both
// and says in the same place what came of it.
import { useState } from "react";
import { Err, Field } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { moved, wantsKey, type Place, type Report, type Source, type SourceView } from "@/lib/linked";
import { dt } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { fill, reasonText } from "@lowcode/data/words";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import type { useDialog } from "@lowcode/ui/useDialog";
import { hostOf, KINDS, Names } from "../parts";

export type Dialog = ReturnType<typeof useDialog>;
const AUTH = [{ value: "none", label: "None" }, { value: "bearer", label: "Bearer token" }, { value: "basic", label: "Account and password" }, { value: "header", label: "Key in a header" }];

export default function Connection({ s, set, was, busy, save, dlg, done }: { s: Source; set: (p: Partial<Source>) => void; was?: SourceView; busy: boolean; save: () => Promise<SourceView | undefined>; dlg: Dialog; /** the state of it is another one now */ done: () => void }) {
  const p = s.place, pg = p.kind === "postgres", put = (x: Partial<Place>) => set({ place: { ...p, ...x } });
  const [value, setValue] = useState(""), [anew, setAnew] = useState(false), [there, setThere] = useState(!!s.secret);
  const [report, setReport] = useState<Report>(), [testing, setTesting] = useState(false), [e, setE] = useState<string>();
  const onServer = there || !!s.secret, asks = wantsKey(p), typed = asks && !onServer && !!value, word = pg || p.auth === "basic" ? "Password" : "Key";
  const ready = !busy && !testing && (pg ? !!p.host?.trim() && !!p.database?.trim() && !!p.user?.trim() : !!p.base?.trim());

  const test = async () => {
    const wait = (was?.used ?? []).filter((u) => u.approved > 0);
    if (was && wait.length && moved(was, s) && !await dlg.confirm(t("Approved actions will wait again"), { ok: t("Save and test"), body: <>
      <p>{t("Somebody else has to approve them for the new address.")}</p><ul className="ox-list-plain">{wait.map((u) => <li key={u.app}>{tx(u.name) || u.app}: {u.tables.join(", ")} ({u.approved})</li>)}</ul></> })) return;
    setE(undefined); setReport(undefined); setTesting(true);
    try {
      const x = await save();
      if (!x) return;
      if (typed) { await api.put(`/api/sources/${x.id}/secret`, { value }); setValue(""); setAnew(false); }
      setReport(await api.post<Report>(`/api/sources/${x.id}/test`, {}));
      done();
    } catch (x) { setE((x as Error).message); } finally { setTesting(false); }
  };
  return <section className="card"><h2>{t("Connection")}</h2>
    <Names label={t("Name")} value={s.name} set={(name) => set({ name })} />
    <Field label={t("Kind")}><Dropdown required disabled={!!was} options={Object.entries(KINDS).map(([k, label]) => ({ value: k, label }))} value={p.kind} onChange={(k: Place["kind"]) => set({ place: k === "postgres" ? { kind: k, port: 5432 } : { kind: k, auth: "bearer" } })} /></Field>
    {pg ? <div className="row2">
      <Field label={t("Server")}><input className="mono" autoComplete="off" spellCheck={false} value={p.host ?? ""} placeholder="db.example.org" onChange={(x) => put({ host: x.target.value })} /></Field>
      <Field label={t("Port")}><input inputMode="numeric" value={p.port || ""} onChange={(x) => put({ port: Number(x.target.value.replace(/\D/g, "").slice(0, 5)) || undefined })} /></Field>
      <Field label={t("Database")}><input className="mono" autoComplete="off" spellCheck={false} value={p.database ?? ""} onChange={(x) => put({ database: x.target.value })} /></Field>
      <Field label={t("Account")}><input className="mono" autoComplete="off" spellCheck={false} value={p.user ?? ""} onChange={(x) => put({ user: x.target.value })} /></Field>
    </div> : <>
      <Field label={t("Address")}><input className="mono" inputMode="url" autoComplete="off" spellCheck={false} value={p.base ?? ""} placeholder="https://api.example.org/v1" onChange={(x) => put({ base: x.target.value })} /></Field>
      <div className="row2">
        <Field label={t("Sign-in")}><Dropdown required options={AUTH.map((x) => ({ ...x, label: t(x.label) }))} value={p.auth || "none"} onChange={(v: string) => put({ auth: v === "none" ? "" : v as Place["auth"] })} /></Field>
        {p.auth === "basic" && <Field label={t("Account")}><input className="mono" autoComplete="off" spellCheck={false} value={p.user ?? ""} onChange={(x) => put({ user: x.target.value })} /></Field>}
        {p.auth === "header" && <Field label={t("Name of the header")}><input className="mono" autoComplete="off" spellCheck={false} value={p.header ?? ""} placeholder="X-Api-Key" onChange={(x) => put({ header: x.target.value })} /></Field>}
      </div></>}
    {asks && <div className="fld"><span className="fld-l" id="ox-key">{t(word)}</span>
      <div className="ox-line"><div className="fb-seg" role="group" aria-labelledby="ox-key">
        <button type="button" aria-pressed={!onServer} className={onServer ? "" : "on"} onClick={() => { setThere(false); set({ secret: undefined }); }}>{t("Typed here")}</button><button type="button" aria-pressed={onServer} className={onServer ? "on" : ""} onClick={() => { setThere(true); setValue(""); }}>{t("Kept on the server")}</button></div>
        {onServer ? <input className="mono" autoComplete="off" spellCheck={false} aria-label={t("Name on the server")} placeholder={t("Name on the server")} value={s.secret ?? ""} onChange={(x) => set({ secret: x.target.value })} />
          : was?.key?.set && !anew ? <><span>{fill(t(was.key.by ? "Set by {name} on {date}" : "Set on {date}"), { name: was.key.by, date: dt(was.key.at) })}</span><button type="button" className="link" onClick={() => setAnew(true)}>{t("Type a new one")}</button></>
          : <input type="password" autoComplete="new-password" aria-label={t(word)} value={value} onChange={(x) => setValue(x.target.value)} />}</div></div>}
    {pg && <Toggle label={t("Encrypted, and the certificate is checked")} on={p.tls !== "off"} set={(on) => put({ tls: on ? undefined : "off" })} />}
    <details className="more" open={!!p.ca || undefined}><summary>{t("Certificate of an authority of their own")}</summary><div className="more-b"><textarea className="mono" rows={5} spellCheck={false} aria-label={t("Certificate of an authority of their own")} placeholder="-----BEGIN CERTIFICATE-----" value={p.ca ?? ""} onChange={(x) => put({ ca: x.target.value })} /></div></details>
    <Field label={t("About it")}><textarea rows={2} value={s.about ?? ""} onChange={(x) => set({ about: x.target.value })} /></Field>
    <Err e={e} />
    {testing && <p className="small muted" role="status">{t("Testing the connection…")}</p>}
    {report && <Told r={report} host={hostOf(s)} />}
    <div className="ox-acts"><button type="button" className="btn" disabled={!ready} onClick={() => void test()}>{t("Save and test")}</button></div>
  </section>;
}

function Told({ r, host }: { r: Report; host: string }) {
  const notes = (r.notes ?? []).map((n) => reasonText(n.code, { host, ...n.args })).filter(Boolean);
  return <><div className={r.ok ? "ok ox-said" : "err ox-said"} role={r.ok ? "status" : "alert"}><div>{r.ok ? `${fill(t("Connected in {ms} ms."), { ms: r.ms.toLocaleString() })}${r.reads || r.writes ? ` ${fill(t("This account can read {reads} tables and change {writes}."), { reads: r.reads.toLocaleString(), writes: r.writes.toLocaleString() })}` : ""}`
    : reasonText(r.code, { host, ...r.args }) || reasonText(r.step, { host }) || t("It could not be reached.")}{r.version && <span className="small muted"> {r.version}</span>}</div></div>
    {[...new Set(notes)].map((n) => <div key={n} className="warn ox-said"><div>{n}</div></div>)}</>;
}
