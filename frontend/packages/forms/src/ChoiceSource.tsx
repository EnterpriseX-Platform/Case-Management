"use client";
// Where the choices of a field come from: typed here, or the entries of a
// list. Used for fields of a form, columns of a table and the case data.
import { useState } from "react";
import type { ChoiceFrom, Field as F } from "@lowcode/core/types";
import { fillable, parentsFor, takesOther } from "@lowcode/core/choice";
import { t } from "@lowcode/core/i18n";
import { listOptions, type ChoiceList as ListDef, useLists } from "@lowcode/core/lists";
import { host } from "@lowcode/core/host";
import Dropdown from "@lowcode/ui/Dropdown";
import { OptionsEditor } from "./FieldParts";
import { Toggle } from "@lowcode/ui/Toggle";
import ListChoice from "@lowcode/ui/ListChoice";

type Part = Pick<F, "from" | "other" | "options">;

export default function ChoiceSource({ f, onChange, beside = [], outer = [], fill, other = true, disabled }: {
  f: F; onChange: (p: Partial<Part>) => void; disabled?: boolean;
  /** Fields next to it (columns of the same row), and those around the table. */
  beside?: F[]; outer?: F[];
  /** A choice can fill in other fields: forms only, not the case data. */ fill?: boolean;
  /** Something not in the list may be allowed. */ other?: boolean;
}) {
  const [byList, setByList] = useState(!!f.from);
  const { lists, error } = useLists(byList || !!f.from);
  const l = lists?.find((x) => x.key === f.from?.list);
  const at = host().href?.(l ? "list" : "lists", l?.key);
  const set = (p: Partial<ChoiceFrom>) => onChange({ from: { ...f.from!, ...p } });
  const above = l?.parent ? [...parentsFor(beside, l.parent, f.key), ...parentsFor(outer, l.parent, f.key)] : [];
  const choose = (key: string) => {
    if (!key) return onChange({ from: undefined });
    const next = lists?.find((x) => x.key === key), up = next?.parent ? parentsFor(beside, next.parent, f.key)[0] ?? parentsFor(outer, next.parent, f.key)[0] : undefined;
    onChange({ from: { list: key, within: up?.key }, options: undefined }); // it depends on the field above it unless the builder says otherwise
  };
  return <>
    <div className="fb-prop"><span>{t("Where the choices come from")}</span>
      <div className="seg cs-seg" role="radiogroup" aria-label={t("Where the choices come from")}>
        {([[false, "Typed here"], [true, "From a list"]] as const).map(([v, label]) => <button key={label} type="button" role="radio" aria-checked={byList === v} disabled={disabled} className={byList === v ? "on" : ""}
          onClick={() => { setByList(v); if (!v && f.from) onChange({ from: undefined, options: f.options?.length ? f.options : [{ value: "option", label: t("Option A") }] }); }}>{t(label)}</button>)}
      </div></div>
    {!byList ? <OptionsEditor options={f.options ?? []} disabled={disabled} onChange={(o) => onChange({ options: o })} /> : <>
      <div className="fb-prop"><span>{t("List")}</span>
        {lists && !lists.length ? <span className="small muted">{t("No lists yet.")}</span>
          : <Dropdown options={listOptions(lists)} value={f.from?.list ?? ""} disabled={disabled} placeholder={t("Choose a list")} onChange={choose} />}
        {error && <span className="ferr">{error}</span>}
        {at && <a className="small" href={at} target="_blank" rel="noopener">{t(l ? "Open this list" : "Open the register of lists")} ↗</a>}
        {f.from && lists && !l && <span className="ferr">{t("This list is not there any more. Choose another one.")}</span>}</div>
      {l?.parent && <div className="fb-prop"><span>{t("Only entries belonging to")}</span>
        <Dropdown options={above.map((x) => ({ value: x.key, label: x.label || x.key }))} value={f.from?.within ?? ""} disabled={disabled} placeholder={t("Not limited")} onChange={(v) => set({ within: v || undefined })} />
        {!above.length && <span className="small muted">{t("To limit it, add a field with choices from this list first")}: {l.parentName}</span>}</div>}
      {l && <div className="fb-prop"><span>{t("Offer only these entries")}</span>
        <ListChoice key={l.key} f={{ key: "only", label: "", type: "multiselect", from: { list: l.key } }} v={f.from?.only} ro={disabled} set={(v) => set({ only: v?.length ? v : undefined })} a={{ "aria-label": t("Offer only these entries") }} />
        <span className="small muted">{t("Leave it empty to offer all of them.")}</span></div>}
      {l && fill && f.type !== "multiselect" && <Fill l={l} from={f.from!} beside={beside.filter((x) => x.key !== f.key)} set={(x) => set({ fill: x })} disabled={disabled} />}
    </>}
    {other && ["select", "multiselect"].includes(f.type) && <Toggle label={t("Accept something that is not in the list")} disabled={disabled} on={takesOther(f)} set={(v) => onChange({ other: v })} />}
  </>;
}

/** What else a choice fills in: a column of the list, and the field it goes to. */
function Fill({ l, from, beside, set, disabled }: { l: ListDef; from: ChoiceFrom; beside: F[]; set: (x?: Record<string, string>) => void; disabled?: boolean }) {
  const now = Object.entries(from.fill ?? {}), [more, setMore] = useState<string>();
  const put = (xs: [string, string][]) => set(xs.length ? Object.fromEntries(xs) : undefined);
  const goes = (col: string) => { const c = l.columns.find((x) => x.key === col); return c ? beside.filter((x) => fillable(c.type, x.type) && !x.calc) : []; };
  const free = l.columns.filter((c) => !now.some(([k]) => k === c.key));
  if (!l.columns.length) return null;
  const line = (col: string, to: string | undefined, i: number) => (
    <div key={i} className="cs-fill">
      <Dropdown options={[...free, ...l.columns.filter((c) => c.key === col)].map((c) => ({ value: c.key, label: c.name }))} value={col} disabled={disabled} placeholder={t("Column of the list")} a={{ "aria-label": t("Column of the list") }}
        onChange={(v) => { if (to === undefined) setMore(v); else put(now.flatMap((x, j) => (j !== i ? [x] : v && goes(v).some((y) => y.key === to) ? [[v, to] as [string, string]] : []))); }} />
      <span aria-hidden>→</span>
      <Dropdown options={goes(col).map((x) => ({ value: x.key, label: x.label || x.key }))} value={to ?? ""} disabled={disabled || !col} placeholder={t("Field to fill in")} a={{ "aria-label": t("Field to fill in") }}
        onChange={(v) => { if (to === undefined) { if (v) { put([...now, [col, v]]); setMore(undefined); } } else put(now.flatMap((x, j) => (j !== i ? [x] : v ? [[col, v] as [string, string]] : []))); }} />
      <button type="button" className="fb-x" disabled={disabled} aria-label={t("Remove")} onClick={() => (to === undefined ? setMore(undefined) : put(now.filter((_, j) => j !== i)))}>×</button>
    </div>);
  return <div className="fb-prop"><span>{t("Also fill in")}</span>
    <div className="fb-rows">{now.map(([c, to], i) => line(c, to, i))}{more !== undefined && line(more, undefined, now.length)}
      {more === undefined && free.length > 0 && !disabled && <button type="button" className="link" onClick={() => setMore("")}>+ {t("Fill in another field")}</button>}
      {now.length > 0 && <span className="small muted">{t("A read-only field always gets the value of the list. Any other can still be changed by the person.")}</span>}</div></div>;
}
