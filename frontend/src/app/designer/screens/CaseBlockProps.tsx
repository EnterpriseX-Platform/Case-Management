"use client";
// Settings of the blocks about one case (components/CaseBlocks.tsx): which of
// its answers they show. The answers are those the newest version asks.
import { useEffect, useState, type ReactNode } from "react";
import { api, type AskedField, type ProcessDef, type Step, type Version, type Widget } from "@/lib/api";
import type { AmountPart } from "@/lib/casehead";
import { t } from "@/lib/i18n";
import { part, withPart, type Text } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { TonePick } from "@lowcode/ui/Tone";
import { Toggle } from "@lowcode/ui/Toggle";
import { inList } from "./edit";
import { Moves, Prop, Seg } from "./PagePicks";

export const OF_CASE = new Set(["fields", "parts", "attachments", "history", "amount", "series", "similar"]);
type P = { w: Widget; set: (p: Partial<Widget>) => void; lang: "th" | "en"; process?: string };
type Opt = { value: string; label: string };
const opts = (fs: { key: string; label?: string }[]): Opt[] => fs.map((f) => ({ value: f.key, label: f.label || f.key }));
const isNum = (f: { type: string }) => ["number", "money"].includes(f.type);

/** What a case type asks. A page of a step is not of one type: it is chosen here, and not kept. */
function useOf(process: string | undefined, on: boolean) {
  const { data: types } = useLoad(() => (on && !process ? api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]) : Promise.resolve([] as ProcessDef[])), [process, on]);
  const [own, setOwn] = useState<string>(), of = process ?? own;
  useEffect(() => { if (!process && !own && types?.length === 1) setOwn(types[0].key); }, [types, process, own]);
  const { data } = useLoad(async () => {
    const v = on && of ? ((await api.get<Version[]>(`/api/processes/${of}/versions`)) ?? [])[0] : undefined;
    if (!v) return undefined;
    const [fields, steps] = await Promise.all([api.get<AskedField[]>(`/api/versions/${v.id}/asked`), api.get<Step[]>(`/api/versions/${v.id}/steps`).catch(() => [] as Step[])]);
    return { fields: fields ?? [], steps: steps ?? [] };
  }, [of, on]);
  return { ...data, pick: !process && (types?.length ?? 0) > 1 && <Prop label="Fields of the case type"><Dropdown options={(types ?? []).map((x) => ({ value: x.key, label: x.name }))} value={own ?? ""} placeholder={t("Choose")} onChange={(v) => setOwn(v || undefined)} /></Prop> };
}

/** A list of things of a block, each with its own settings. */
function Items<T>({ label, items = [], most, add, blank, name, set, row }: { label: string; items?: T[]; most: number; add: string; blank: T; name: (x: T) => string; set: (x?: T[]) => void; row: (x: T, i: number) => ReactNode }) {
  const put = (x: T[]) => set(x.length ? x : undefined);
  return <Prop label={label}><div className="bp-items">{items.map((x, i) => <div key={i} className="bp-item"><div className="pd-it"><b>{name(x) || t("Not chosen yet")}</b><Moves i={i} n={items.length} name={name(x)} move={(by) => put(inList.move(items, i, by))} drop={() => put(inList.drop(items, i))} /></div>{row(x, i)}</div>)}
    {items.length < most && <button type="button" className="btn-s" onClick={() => put([...items, blank])}>{t(add)}</button>}</div></Prop>;
}

export default function CaseBlockProps({ w, set, lang, process }: P) {
  const { fields = [], steps = [], pick } = useOf(process, !["history", "similar"].includes(w.widget));
  const label = (k?: string) => fields.find((f) => f.key === k)?.label || k || "", tables = fields.filter((f) => f.columns?.length), nums = fields.filter(isNum);
  const choose = (value: string | undefined, of: Opt[], put: (k?: string) => void, name: string) => <Dropdown options={value && !of.some((x) => x.value === value) ? [...of, { value, label: value }] : of} value={value ?? ""} placeholder={t(name)} a={{ "aria-label": t(name) }} onChange={(k) => put(k || undefined)} />;
  const words = (v: Text | undefined, put: (x?: Text) => void, name: string) => <label className="fb-prop"><span>{t(name)}</span><input value={part(v, lang)} maxLength={200} onChange={(x) => put(withPart(v, lang, x.target.value) || undefined)} /></label>;
  const small = (v: Text | undefined, put: (x?: Text) => void, name: string) => <input value={part(v, lang)} maxLength={200} aria-label={t(name)} placeholder={t(name)} onChange={(x) => put(withPart(v, lang, x.target.value) || undefined)} />;

  if (w.widget === "similar") return <Seg label="How it looks" of={[["", "A list"], ["table", "A table with the number found"]] as const} value={w.look === "table" ? "table" : ""} onChange={(k) => set({ look: k || undefined })} />;
  if (w.widget === "history") return <Seg label="How much" of={[[0, "All as a table"], [4, "Last 4"], [6, "Last 6"], [10, "Last 10"]] as const} value={([4, 6, 10].includes(w.count ?? 0) ? w.count : 0) as 0} onChange={(n: number) => set({ count: n || undefined })} />;
  if (w.widget === "parts") return <>{pick}<Prop label="Form of the step">{choose(w.step, opts(steps.filter((s) => s.binding?.formKey).map((s) => ({ key: s.nodeId, label: s.name }))), (step) => set({ step }), "The first step with a form")}</Prop></>;
  if (w.widget === "attachments") return <>{pick}<Items label="Papers to look for" items={w.fields} most={40} add="Add a paper" blank="" name={(x) => label(typeof x === "string" ? x : x.key)} set={(x) => set({ fields: x })}
    row={(x, i) => choose(typeof x === "string" ? x : x.key, opts(fields.filter((f) => f.type === "file")), (k) => set({ fields: w.fields!.map((y, n) => (n === i ? k ?? "" : y)) }), "Question that asks for a file")} /></>;
  if (w.widget === "fields") return <>{pick}
    <Seg label="How it looks" of={[["", "Name beside the value"], ["blocks", "Name above the value"]] as const} value={w.look === "blocks" ? "blocks" : ""} onChange={(k) => set({ look: k || undefined })} />
    <Items label="Answers shown" items={w.fields} most={40} add="Add an answer" blank="" name={(x) => label(typeof x === "string" ? x : x.key)} set={(x) => set({ fields: x })}
      row={(x, i) => { const key = typeof x === "string" ? x : x.key, under = typeof x === "string" ? [] : x.under ?? [], put = (k: string, u: string[]) => set({ fields: w.fields!.map((y, n) => (n === i ? (u.length ? { key: k, under: u } : k) : y)) }); return <>
        {choose(key, opts(fields), (k) => put(k ?? "", under), "Choose a field")}
        <Dropdown multiple options={opts(fields.filter((f) => f.key !== key && !f.columns?.length))} value={under} placeholder={t("Smaller below it")} a={{ "aria-label": t("Smaller below it") }} onChange={(v: string[]) => put(key, v)} /></>; }} /></>;
  if (w.widget === "amount") {
    const top = w.top, cols = (k?: string) => tables.find((f) => f.key === k)?.columns ?? [];
    const one = (x: AmountPart) => (typeof x === "string" ? { field: x } : x), put = (i: number, p: Partial<Exclude<AmountPart, string>>) => set({ parts: w.parts!.map((y, n) => { if (n !== i) return y; const z = { ...one(y), ...p }; return z.label || z.table ? z : z.field; }) });
    return <>{pick}
      <Prop label="The amount">{choose(w.field, opts(nums), (field) => set({ field }), "Choose a number")}</Prop>
      {words(w.unit, (unit) => set({ unit }), "Unit after the amount")}
      <Items label="Made of" items={w.parts} most={40} add="Add a part" blank={"" as AmountPart} name={(x) => part(one(x).label, lang) || label(one(x).field)} set={(parts) => set({ parts })} row={(x, i) => { const p = one(x), c = cols(p.table).find((y) => y.key === p.column); return <>
        {choose(p.field, opts(nums), (field) => put(i, { field: field ?? "" }), "Choose a number")}{small(p.label, (l) => put(i, { label: l }), "Another name")}
        <Dropdown options={[{ value: "-", label: t("Rows are not counted") }, ...opts(tables)]} value={p.table ?? "-"} a={{ "aria-label": t("Count the rows of") }} onChange={(k) => put(i, { table: !k || k === "-" ? undefined : k, column: undefined, is: undefined })} />
        {p.table && choose(p.column, opts(cols(p.table)), (column) => put(i, { column, is: undefined }), "whose column")}
        {p.column && (c?.options?.length ? choose(p.is, c.options, (is) => put(i, { is }), "is") : <input value={p.is ?? ""} aria-label={t("is")} placeholder={t("is")} onChange={(v) => put(i, { is: v.target.value || undefined })} />)}</>; }} />
      <Toggle label={t("Show the largest rows of a table")} on={!!top} set={(on) => set({ top: on ? { table: tables[0]?.key } : undefined, ...(on ? {} : { rows: undefined }) })} />
      {top && <>{choose(top.table, opts(tables), (table) => set({ top: { table, count: top.count } }), "Table")}{choose(top.label, opts(cols(top.table)), (l) => set({ top: { ...top, label: l } }), "Column with the name")}{choose(top.figure, opts(cols(top.table).filter(isNum)), (figure) => set({ top: { ...top, figure } }), "Column with the figure")}
        <Seg label="Rows" of={[[3, "3"], [5, "5"], [10, "10"]] as const} value={(top.count ?? 5) as 5} onChange={(count: number) => set({ top: { ...top, count } })} />{words(w.rows, (rows) => set({ rows }), "Words after the number of rows")}</>}</>;
  }
  if (w.widget === "series") {
    const ss = w.series ?? [], gs = w.groups ?? [], from = opts((w.table ? tables.find((f) => f.key === w.table)?.columns ?? [] : fields).filter(isNum));
    // every group has one field for each series, also when series come and go
    const series = (list?: typeof ss) => { const n = list ?? [], was = n.map((x) => ss.indexOf(x)); set({ series: list, groups: gs.map((g) => ({ ...g, of: n.map((_, i) => g.of?.[was[i]] ?? "") })) }); };
    return <>{pick}
      <Prop label="Figures from"><Dropdown options={[{ value: "-", label: t("The answers of the case") }, ...tables.map((f) => ({ value: f.key, label: `${t("Sum of the columns of")} ${f.label || f.key}` }))]} value={w.table ?? "-"} onChange={(k) => set({ table: !k || k === "-" ? undefined : k, groups: gs.map((g) => ({ ...g, of: ss.map(() => "") })) })} /></Prop>
      <Items label="Series" items={ss} most={4} add="Add a series" blank={{}} name={(x) => part(x.label, lang)} set={series} row={(x, i) => { const put = (p: Partial<typeof x>) => set({ series: inList.set(ss, i, p) }); return <>{small(x.label, (l) => put({ label: l }), "Name")}{small(x.unit, (unit) => put({ unit }), "Unit")}<TonePick value={x.tone ?? String(i + 1)} label={part(x.label, lang) || t("Series")} onChange={(tone) => put({ tone })} /></>; }} />
      <Items label="Groups" items={gs} most={24} add="Add a group" blank={{ of: ss.map(() => "") }} name={(x) => part(x.label, lang)} set={(groups) => set({ groups })} row={(x, i) => <>{small(x.label, (l) => set({ groups: inList.set(gs, i, { label: l }) }), "Name")}
        {ss.map((s, j) => <div key={j}>{choose(x.of?.[j], from, (k) => set({ groups: inList.set(gs, i, { of: ss.map((_, n) => (n === j ? k ?? "" : x.of?.[n] ?? "")) }) }), part(s.label, lang) || "Choose a number")}</div>)}</>} /></>;
  }
  return null;
}
