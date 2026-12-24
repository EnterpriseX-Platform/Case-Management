"use client";
// The setting of a case type: the kinds of request the page that opens a case
// shows as cards, and the values a case of each begins with.
import { useState } from "react";
import { api, DataFieldDef, Field, Offer } from "@/lib/api";
import { t } from "@/lib/i18n";
import { identKey } from "@lowcode/core/keys";
import { said } from "@lowcode/core/said";
import type { Text } from "@lowcode/core/text";
import Dropdown from "@lowcode/ui/Dropdown";
import ListChoice from "@lowcode/ui/ListChoice";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { Err } from "@/components/ui";

type Opt = { value: string; label: string };
const FITS = ["text", "select", "radio", "enum", "number", "money", "checkbox", "boolean", "org"];
const word = (x: Text | undefined, l: "th" | "en") => (typeof x === "string" ? (l === "th" ? x : "") : x?.[l] ?? "");

export default function OfferSettings({ vid, value, fields, roles, rounds, disabled, onSaved }: { vid: string; value?: Offer[]; fields: DataFieldDef[]; roles: Opt[]; rounds: Opt[]; disabled?: boolean; onSaved: () => void }) {
  const [list, setList] = useState<Offer[]>(value ?? []), [dirty, setDirty] = useState(false), [ok, setOk] = useState(false), [e, setE] = useState<string>();
  const guard = useUnsaved(dirty);
  const set = (x: Offer[]) => { setList(x); setDirty(true); setOk(false); setE(undefined); };
  const put = (i: number, x: Partial<Offer>) => set(list.map((o, j) => (j === i ? { ...o, ...x } : o)));
  const save = () => api.put(`/api/versions/${vid}/offers`, { offers: list }).then(() => { setDirty(false); setOk(true); onSaved(); }).catch((x) => setE(said(x)));
  const may = fields.filter((f) => FITS.includes(f.type) && !f.calc), of = (k: string) => fields.find((f) => f.key === k);
  const words = (i: number, k: "tag" | "label" | "text" | "go", name: string) => (["th", "en"] as const).map((l) => (
    <label key={k + l} className="fld"><span className="fld-l">{t(name)} ({t(l === "th" ? "Thai" : "English")})</span>
      <input value={word(list[i][k], l)} disabled={disabled} onChange={(x) => { const was = list[i][k], n = { th: word(was, "th"), en: word(was, "en"), [l]: x.target.value }; put(i, { [k]: n.th || n.en ? n : k === "label" ? {} : undefined }); }} /></label>));
  const setVar = (i: number, k: string, v: unknown) => { const vars = { ...list[i].vars }; if (v === undefined) delete vars[k]; else vars[k] = v; put(i, { vars: Object.keys(vars).length ? vars : undefined }); };
  return <section className="card">
    {guard}
    <div className="st-h"><h2>{t("Kinds of request")}</h2>{!disabled && <span className="actions">{ok && <span className="small th-ok" role="status">{t("Saved")}</span>}<button className="btn-s" disabled={!dirty} onClick={save}>{t("Save")}</button></span>}</div>
    <Err e={e} />
    {list.map((o, i) => <fieldset key={o.key} className="of-s" disabled={disabled}>
      <legend>{word(o.label, "th") || word(o.label, "en") || t("Kind of request")}</legend>
      <div className="of-w">{words(i, "label", "Name")}{words(i, "tag", "Word above the name")}{words(i, "text", "What it is for")}{words(i, "go", "Word on its link")}</div>
      <div className="lbl">{t("Values the case begins with")}</div>
      {Object.entries(o.vars ?? {}).map(([k, v]) => { const f = of(k), yes = ["checkbox", "boolean"].includes(f?.type ?? ""); return (
        <div key={k} className="of-v"><span>{f?.label || k}</span>
          {f?.from ? <ListChoice f={{ ...f, type: "select" } as Field} v={v} ro={disabled} a={{ "aria-label": f.label || k }} around={o.vars} set={(x) => setVar(i, k, x ?? "")} />
            : yes || f?.options?.length ? <Dropdown disabled={disabled} a={{ "aria-label": f?.label || k }} value={String(v ?? "")} options={yes ? [{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }] : f!.options!} onChange={(x) => setVar(i, k, yes ? x === "true" : x)} />
            : <input aria-label={f?.label || k} type={["number", "money"].includes(f?.type ?? "") ? "number" : "text"} step="any" value={String(v ?? "")} onChange={(x) => setVar(i, k, ["number", "money"].includes(f?.type ?? "") && x.target.value !== "" ? Number(x.target.value) : x.target.value)} />}
          <button type="button" className="pk-x" aria-label={`${t("Remove")} ${f?.label || k}`} onClick={() => setVar(i, k, undefined)}>×</button></div>); })}
      <Dropdown disabled={disabled} a={{ "aria-label": t("Add a value") }} placeholder={t("Add a value")} value="" options={may.filter((f) => !(f.key in (o.vars ?? {}))).map((f) => ({ value: f.key, label: f.label || f.key }))} onChange={(k) => k && setVar(i, k, ["checkbox", "boolean"].includes(of(k)?.type ?? "") ? true : of(k)?.options?.[0]?.value ?? "")} />
      <div className="lbl">{t("Offered to")}</div>
      <Dropdown multiple disabled={disabled} options={roles} value={o.roles ?? []} placeholder="Everybody who may open such cases" onChange={(x: string[]) => put(i, { roles: x.length ? x : undefined })} />
      {(rounds.length > 0 || o.round) && <><div className="lbl">{t("Only while this round is open")}</div>
        <Dropdown disabled={disabled} options={[{ value: "", label: t("Any round") }, ...rounds]} value={o.round ?? ""} onChange={(x) => put(i, { round: x || undefined })} /></>}
      {!disabled && <div className="of-b"><button type="button" className="btn-s" disabled={i === 0} onClick={() => { const n = [...list]; [n[i - 1], n[i]] = [n[i], n[i - 1]]; set(n); }}>{t("Move up")}</button><button type="button" className="btn-s" onClick={() => set(list.filter((_, j) => j !== i))}>{t("Remove")}</button></div>}
    </fieldset>)}
    {!disabled && <button type="button" className="link" onClick={() => set([...list, { key: identKey("", "o", list.map((x) => x.key).concat("o")), label: {} }])}>+ {t("Add a kind of request")}</button>}
  </section>;
}
