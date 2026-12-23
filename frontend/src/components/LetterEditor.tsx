"use client";
// Templates of letters: a list, the text with places for the data, and how
// it will look.
import { useState } from "react";
import type { DataFieldDef, LetterDef } from "@/lib/api";
import { t } from "@/lib/i18n";
import { slugKey } from "@lowcode/core/keys";
import { OWN_SLOTS, sampleFill, slotsOf } from "@/lib/letters";
import Dropdown from "@lowcode/ui/Dropdown";
import RichText from "@lowcode/ui/RichText";
import RichWrite from "@lowcode/ui/RichWrite";
import { roleText } from "@/lib/app";

type Opt = { value: string; label: string };
const START = "## {{org.name}}\n\nที่ {{letter.no}}\n\nวันที่ {{letter.date}}\n\n";

export default function LetterEditor({ letters, fields, stages, roles, disabled, onChange }: { letters: LetterDef[]; fields: DataFieldDef[]; stages: Opt[]; roles: string[]; disabled?: boolean; onChange: (l: LetterDef[]) => void }) {
  const [at, setAt] = useState(0);
  const l = letters[at];
  const set = (p: Partial<LetterDef>) => onChange(letters.map((x, i) => (i === at ? { ...x, ...p } : x)));
  const usable = fields.filter((f) => f.type !== "file" && f.type !== "consent");
  const data = usable.map((f) => ({ value: f.key, label: f.label || f.key }));
  const slots = [...data, ...OWN_SLOTS.map(([value, x]) => ({ value, label: t(x) }))];
  const label = (k: string) => slots.find((x) => x.value === k)?.label ?? k;
  const unknown = l ? slotsOf(l.body).filter((k) => !slots.some((x) => x.value === k)) : [];
  const add = () => { onChange([...letters, { key: slugKey("", "letter", letters.map((x) => x.key)), name: t("New letter"), body: START }]); setAt(letters.length); };
  if (!letters.length) return <section className="card"><h3>{t("Letters")}</h3><p className="muted">{t("A letter is written from a text with places for the data of the case. It gets a number and a code that anybody can check.")}</p>{!disabled && <button className="btn" onClick={add}>{t("Add a letter")}</button>}</section>;
  return (<>
    <div className="tabs lt-tabs">{letters.map((x, i) => <button key={x.key} className={i === at ? "on" : ""} onClick={() => setAt(i)}>{x.name || x.key}</button>)}{!disabled && <button onClick={add}>+ {t("Add a letter")}</button>}</div>
    {l && <div className="lt-edit">
      <section className="card">
        <label className="fld"><span className="fld-l">{t("Name of the letter")}</span><input value={l.name} disabled={disabled} onChange={(x) => set({ name: x.target.value })} /></label>
        {!disabled && <div className="fld"><span className="fld-l">{t("Text")}</span><RichWrite key={l.key} label={t("Text")} rows={16} value={l.body} slots={slots} onChange={(body) => set({ body })} />
          {unknown.length > 0 && <div className="err small">{t("The case has no such data")}: {unknown.join(", ")}</div>}</div>}
        <div className="row2">
          <div className="fld"><span className="fld-l">{t("Can be issued in")}</span><Dropdown multiple disabled={disabled} options={stages} value={l.stages ?? []} onChange={(x) => set({ stages: x })} placeholder={t("Any stage")} /></div>
          <div className="fld"><span className="fld-l">{t("Issued by")}</span><Dropdown multiple allowCustom disabled={disabled} options={roles.map((r) => ({ value: r, label: roleText(r) || r }))} value={l.roles ?? []} onChange={(x) => set({ roles: x })} placeholder={t("Whoever works on the case, except who applied")} /></div>
        </div>
        <div className="fld"><span className="fld-l">{t("Shown when somebody checks the code")}</span><Dropdown multiple disabled={disabled} options={data} value={l.shows ?? []} onChange={(x) => set({ shows: x })} placeholder={t("Only number, date and whether it counts")} />
          <p className="small muted">{t("Choose what a forger would change, such as the amount. Everybody who has the paper can see it.")}</p></div>
        <label className="chk"><input type="checkbox" disabled={disabled} checked={!!l.public} onChange={(x) => set({ public: x.target.checked })} /> {t("Also shown to who sent the case in from the web")}</label>
        {!disabled && <div className="bar"><button className="link danger" onClick={() => { onChange(letters.filter((_, i) => i !== at)); setAt(Math.max(0, at - 1)); }}>{t("Remove")}</button></div>}
      </section>
      <div className="lt-prev"><div className="lt-sheet" lang="th"><RichText text={l.body} fill={sampleFill(l, label, (k) => fields.find((f) => f.key === k)?.columns?.map((c) => c.label || c.key))} /></div></div>
    </div>}
  </>);
}
