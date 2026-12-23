"use client";
// The form of the case numbers: a row of parts, with an example that follows
// every change. It belongs to the case type, not to a version.
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import { Err } from "@/components/ui";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { api, ProcessDef } from "@/lib/api";
import { example, mayAdd, newPart, NumberFormat as Format, NumberPart, numberWrong, PARTS, restartText, USUAL } from "@/lib/casenumber";
import { t } from "@/lib/i18n";
import { said } from "@lowcode/core/said";

export type Ask = { value: string; label: string; options?: { value: string; label: string }[] };

export default function NumberFormat({ p, fields, disabled, onSaved }: { p: ProcessDef; fields: Ask[]; disabled?: boolean; onSaved: () => void }) {
  const [ps, setPs] = useState<NumberPart[] | null>(p.number?.parts ?? null);
  const [dirty, setDirty] = useState(false);
  const [e, setE] = useState<string>();
  const [ok, setOk] = useState(false);
  const guard = useUnsaved(dirty);
  const set = (x: NumberPart[] | null) => { setPs(x); setDirty(true); setOk(false); setE(undefined); };
  const put = (i: number, x: Partial<NumberPart>) => set(ps!.map((o, j) => (j === i ? { ...o, ...x } : o)));
  const move = (i: number, d: number) => { const n = ps!.slice(); [n[i], n[i + d]] = [n[i + d], n[i]]; set(n); };
  const wrong = ps ? numberWrong(ps) : undefined;
  const answers = Object.fromEntries(fields.map((f) => [f.value, f.options?.[0]?.value ?? ""]));
  const sample = { prefix: p.numberPrefix || p.key.toUpperCase(), now: new Date(), answers };
  const shown = ps ?? USUAL;
  const save = () => {
    if (wrong) { setE(wrong); return; }
    api.put<ProcessDef>(`/api/processes/${encodeURIComponent(p.key)}/number`, { number: ps ? ({ parts: ps } satisfies Format) : null }).then(() => { setDirty(false); setOk(true); onSaved(); }).catch((x) => setE(said(x)));
  };
  return (
    <section className="card">
      {guard}
      <div className="st-h"><h2>{t("Case numbers")}</h2>{!disabled && <span className="actions">{ok && <span className="small th-ok" role="status">{t("Saved")}</span>}<button className="btn-s" disabled={!dirty} onClick={save}>{t("Save")}</button></span>}</div>
      <p className="muted small">{t("They count for every version at once. Cases that are open keep their numbers.")}</p>
      <div className="nf-ex" aria-live="polite"><span className="small muted">{t("A case opened today")}</span><b>{example(shown, sample)}</b><span className="small muted">{t("the next one")} {example(shown, sample, 2)}</span></div>
      <Err e={e} />
      <div className="st-tg"><Toggle label={t("Build the number from parts")} on={!!ps} disabled={disabled} set={(on) => set(on ? USUAL : null)} /></div>
      {ps && <>
        <ol className="nf">{ps.map((x, i) => <li key={i}>
          <span className="nf-k">{t(PARTS.find(([k]) => k === x.kind)![1])}</span>
          <div className="nf-s"><Settings x={x} fields={fields} disabled={disabled} set={(y) => put(i, y)} /></div>
          {!disabled && <span className="nf-a">
            <button className="btn-s" disabled={i === 0} aria-label={t("Move up")} onClick={() => move(i, -1)}>↑</button>
            <button className="btn-s" disabled={i === ps.length - 1} aria-label={t("Move down")} onClick={() => move(i, 1)}>↓</button>
            <button className="btn-s" aria-label={t("Remove")} onClick={() => set(ps.filter((_, j) => j !== i))}>×</button></span>}
        </li>)}</ol>
        {!disabled && ps.length < 12 && <div className="nf-add">{mayAdd(ps).map(([k, l]) => <button key={k} className="link" onClick={() => set([...ps, newPart(k)])}>+ {t(l)}</button>)}</div>}
        {wrong ? <div className="ferr" role="status">{wrong}</div> : <p className="small muted">{restartText(ps)}</p>}
        {ps.some((x) => x.kind === "field") && <p className="small muted">{t("The number holds an answer, so it is given when the start form is sent in. Until then the case shows a number that begins with NEW.")}</p>}
      </>}
    </section>
  );
}

function Settings({ x, fields, set, disabled }: { x: NumberPart; fields: Ask[]; set: (y: Partial<NumberPart>) => void; disabled?: boolean }) {
  const again = (label: string) => <label className="nf-c"><input type="checkbox" disabled={disabled} checked={!!x.restart} onChange={(e) => set({ restart: e.target.checked || undefined })} /> {label}</label>;
  switch (x.kind) {
    case "text": return <input className="nf-t" maxLength={20} disabled={disabled} aria-label={t("Fixed text")} value={x.text ?? ""} onChange={(e) => set({ text: e.target.value.replace(/\s/g, "") })} />;
    case "year": {
      const y = new Date().getFullYear(), v = `${x.be ? "be" : "ce"}${x.digits === 2 ? 2 : 4}`;
      const opts = [["be4", String(y + 543)], ["be2", String(y + 543).slice(-2)], ["ce4", String(y)], ["ce2", String(y).slice(-2)]];
      return <><Dropdown a={{ "aria-label": t("Year") }} disabled={disabled} value={v} onChange={(z) => z && set({ be: z.startsWith("be") || undefined, digits: Number(z.slice(2)) })}
        options={opts.map(([value, l]) => ({ value, label: l, hint: t(value.startsWith("be") ? "Buddhist era" : "Christian era") }))} />{again(t("count from 1 every year"))}</>;
    }
    case "month": return again(t("count from 1 every month"));
    case "org": return again(t("every organisation has its own count"));
    case "run": return <label className="nf-c">{t("digits")} <input type="number" min={1} max={10} disabled={disabled} value={x.digits ?? 4} onChange={(e) => set({ digits: Math.max(1, Math.min(10, Number(e.target.value) || 1)) })} /></label>;
    case "field": {
      const f = fields.find((y) => y.value === x.field);
      return <><Dropdown a={{ "aria-label": t("An answer of the start form") }} disabled={disabled} value={x.field} options={fields.map((y) => ({ value: y.value, label: y.label }))} onChange={(v) => set({ field: v, codes: undefined })} placeholder={t("Choose a question")} />
        {again(t("every answer has its own count"))}
        {!!f?.options?.length && <div className="nf-o"><span className="small muted">{t("What stands in the number for each choice")}</span>
          {f.options.map((o) => <label key={o.value}><span>{o.label}</span><input maxLength={20} disabled={disabled} value={x.codes?.[o.value] ?? ""} placeholder={example([{ kind: "field", field: "a" }], { prefix: "", now: new Date(), answers: { a: o.value } })}
            onChange={(e) => set({ codes: { ...x.codes, [o.value]: e.target.value.replace(/\s/g, "") } })} /></label>)}</div>}</>;
    }
  }
  return null;
}
