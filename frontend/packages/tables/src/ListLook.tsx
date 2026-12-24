"use client";
// What a list looks like beyond its columns: cards, the button in a row, the
// tabs it stands in, the orders it offers and the band above it.
import { useRef } from "react";
import Dropdown, { type Option } from "@lowcode/ui/Dropdown";
import { RuleList, type DashField, type Subject } from "@lowcode/ui/RuleList";
import { Toggle } from "@lowcode/ui/Toggle";
import { TonePick } from "@lowcode/ui/Tone";
import { part, tx, withPart, type Text } from "@lowcode/core/text";
import { t } from "@lowcode/core/i18n";
import { keyOf, sortWord, underOf, withoutGroup, withSummary, type Card, type CaseView, type Part, type Sort, type Summary } from "./caselist";
import Pick from "./Pick";

type Fields = { rules: DashField[]; columns: Option[]; types: Record<string, string> };
type Props = { v: CaseView; set: (x: Partial<CaseView>) => void; f: Fields; lists: CaseView[] };
const NONE = () => ({ value: "", label: t("None") });

/** The two languages of a text; nothing written is no text. */
function Words({ label, value, onChange, usual }: { label: string; value?: Text; onChange: (x?: Text) => void; /** what stands there without it */ usual?: string }) {
  const put = (l: "th" | "en", x: string) => { const n = withPart(value, l, x); onChange(tx(n) ? n : undefined); };
  return <>{(["th", "en"] as const).map((l) => <label key={l} className="fld"><span className="fld-l">{label} ({l === "th" ? "ไทย" : "English"})</span><input value={part(value, l)} placeholder={usual} onChange={(x) => put(l, x.target.value)} /></label>)}</>;
}

export default function ListLook({ v, set, f, lists, subjects }: Props & { subjects: Subject[] }) {
  const money = v.columns.map((c) => (typeof c === "string" ? c : c.key)).find((k) => f.types[k] === "money");
  // the places the server fills when none are named, to start from
  const card: Card = v.card ?? { title: "title", under: ["number"], state: "stage", figure: money, date: "createdAt" };
  const kept = useRef<Card>(undefined); // the cards as they were, for who looks at the table and comes back
  const put = (x: Partial<Card>) => set({ card: { ...card, ...x } });
  const all = f.columns, numbers = all.filter((c) => ["money", "number"].includes(f.types[c.value])), days = all.filter((c) => ["date", "time"].includes(f.types[c.value]));
  const values = card.tile?.startsWith("data.") ? subjects.flatMap((s) => s.fields).find((x) => "data." + x.key === card.tile)?.options ?? [] : [];
  const word = (k: string, x?: Text) => { const n = { ...(card.tileWords ?? {}) }; if (x) n[k] = x; else delete n[k]; put({ tileWords: Object.keys(n).length ? n : undefined }); };
  const sets = Array.from(new Set([...lists.map((l) => l.set), v.set].filter((x): x is string => !!x && x !== "-")));
  const sorts = v.sorts ?? [], order = (n: Sort[]) => set({ sorts: n.length ? n : undefined });
  // the group of the summary has a place of its own on a card
  const name = (k: string) => all.find((c) => c.value === k)?.label ?? k.replace(/^data\./, "");
  const shown = Array.from(new Set([...v.columns.flatMap((c) => [keyOf(c), ...underOf(c)]), ...(v.look === "cards" ? [...(card.under ?? []), card.figure ?? ""] : []), ...(v.asks ?? [])])).filter(Boolean);
  const own = (k: string, x?: Text) => { const n = { ...(v.labels ?? {}) }; if (x) n[k] = x; else delete n[k]; set({ labels: Object.keys(n).length ? n : undefined }); };
  const few = all.filter((c) => ["caseType", "summary", "stage", "status", "step", "organisation", "fiscalYear"].includes(c.value) || (c.value.startsWith("data.") && !["money", "number", "longtext", "date", "time", "file"].includes(f.types[c.value])));
  return (<>
    <div className="cx-2">
      <Pick label={t("Shown as a")} value={v.look ?? ""} onChange={(x) => { if (v.card) kept.current = v.card; set({ look: x || undefined, card: x ? kept.current ?? card : undefined }); }} options={[{ value: "", label: t("Table") }, { value: "cards", label: t("Cards") }]} />
      <div className="fld"><span className="fld-l">{t("Stands in the row of tabs")}</span><Dropdown allowCustom value={v.set ?? ""} placeholder={t("The usual one")} options={[{ value: "", label: t("The usual one") }, { value: "-", label: t("On no tabs") }, ...sets.map((x) => ({ value: x, label: x }))]} onChange={(x) => set({ set: x || undefined })} /></div>
    </div>
    {v.look === "cards" && <>
      <div className="cx-2">
        <Pick label={t("Tile in front")} value={card.tile ?? ""} onChange={(x) => put({ tile: x || undefined, tileWords: undefined })} options={[NONE(), ...all]} />
        <Pick label={t("Title")} value={card.title ?? "title"} onChange={(x) => put({ title: x || undefined })} options={all} />
        <div className="fld"><span className="fld-l">{t("Under the title")}</span><Dropdown multiple placeholder={t("None")} value={card.under ?? []} options={all} onChange={(x: string[]) => put({ under: x.length ? x.slice(0, 5) : undefined })} /></div>
        <Pick label={t("State")} value={card.state ?? ""} onChange={(x) => put({ state: x || undefined })} options={[NONE(), ...all]} />
        <Pick label={t("Figure")} value={card.figure ?? ""} onChange={(x) => put({ figure: x || undefined })} options={[NONE(), ...numbers]} />
        <Pick label={t("Date")} value={card.date ?? ""} onChange={(x) => put({ date: x || undefined })} options={[NONE(), ...days]} />
      </div>
      {card.tile && <div className="cx-2"><Words label={t("Small word in the tile")} value={card.tileLabel} onChange={(x) => put({ tileLabel: x })} />
        {values.map((o) => <Words key={o.value} label={`${t("Short for")} ${o.label}`} value={card.tileWords?.[o.value]} onChange={(x) => word(o.value, x)} />)}</div>}
    </>}
    <Toggle label={t("A button to the work the reader has to do")} on={!!v.act} set={(x) => set({ act: x ? { label: { th: "ดำเนินการ", en: "Continue" } } : undefined })} />
    {v.act && <><div className="cx-2"><Words label={t("Text of the button")} value={v.act.label} onChange={(x) => set({ act: { ...v.act, label: x ?? "" } })} /></div>
      <Toggle label={t("The button stands out")} on={!!v.act.main} set={(x) => set({ act: { ...v.act!, main: x || undefined } })} /></>}
    <div className="cx-2">
      <Words label={t("Title of the page")} usual={v.name} value={v.heading} onChange={(x) => set({ heading: x })} />
      <Words label={t("In the empty search box")} usual={t("Search in this list")} value={v.hint} onChange={(x) => set({ hint: x })} />
      <div className="fld"><span className="fld-l">{t("Choices beside the search box")}</span><Dropdown multiple placeholder={t("The usual ones")} value={v.asks ?? []} options={few} onChange={(x: string[]) => set({ asks: x.length ? x.slice(0, 6) : undefined })} /></div>
    </div>
    {v.summary && <><Toggle label={t("A line under the title with the number and the total")} on={!!v.lead} set={(x) => set({ lead: x ? {} : undefined })} />
      {v.lead && <div className="cx-2"><Words label={t("Word before the total")} usual={tx(v.summary.label)} value={v.lead.figure} onChange={(x) => set({ lead: { figure: x } })} /></div>}</>}
    <Toggle label={t("A button to open a new case")} on={!v.new?.off} set={(x) => set({ new: x ? undefined : { off: true } })} />
    {!v.new?.off && <div className="cx-2"><Words label={t("Text of the button")} usual={t("New case")} value={v.new?.label} onChange={(x) => set({ new: x ? { label: x } : undefined })} /></div>}
    <div className="fld-l">{t("What the columns are called here")}</div>
    <div className="cx-2">{shown.map((k) => <Words key={k} label={name(k)} usual={name(k)} value={v.labels?.[k]} onChange={(x) => own(k, x)} />)}</div>
    <div className="fld-l">{t("Orders to choose from")}</div>
    <div className="cx-marks">{sorts.map((s, i) => { const one = (x: Partial<Sort>) => order(sorts.map((y, j) => (j === i ? { ...y, ...x } : y))); return (
      <div key={i} className="cl-sort">
        <Pick label={t("Sort by")} value={s.key} onChange={(x) => x && one({ key: x })} options={all} />
        <Pick label={t("Sort direction")} value={s.dir === "desc" ? "desc" : ""} onChange={(x) => one({ dir: x || undefined })} options={[{ value: "", label: t("Smallest or first letter first") }, { value: "desc", label: t("Largest or last letter first") }]} />
        <Words label={t("Name")} value={s.label} onChange={(x) => one({ label: x })} />
        <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${tx(s.label) || sortWord(s.key, s.dir === "desc")}`} onClick={() => order(sorts.filter((_, j) => j !== i))}>×</button>
      </div>); })}
      <button type="button" className="link small" onClick={() => order([...sorts, { key: "createdAt", dir: "desc" }])}>+ {t("Order")}</button></div>
    <div className="cx-2"><Words label={t("Said when nothing is found")} value={v.empty} onChange={(x) => set({ empty: x })} /></div>
  </>);
}

export function ListSummary({ v, set, f, lists }: Props) {
  const s = v.summary;
  // a summary that loses its groups takes them along wherever the list speaks of them
  const change = (n?: Summary) => set(withSummary(v, n));
  const put = (x: Partial<Summary>) => change({ ...s, ...x });
  const numbers = f.columns.filter((c) => c.value.startsWith("data.") && ["money", "number"].includes(f.types[c.value]));
  const how = s?.by === "stage" ? "stage" : s?.groups ? "groups" : "";
  const groups = s?.groups ?? [], one = (i: number, x: Partial<Part>) => put({ groups: groups.map((g, j) => (j === i ? { ...g, ...x } : g)) });
  return (<>
    <Toggle label={t("A summary above the list")} on={!!s} set={(x) => change(x ? { figure: numbers[0]?.value, by: "stage" } : undefined)} />
    {s && <>
      <div className="cx-2">
        <Pick label={t("Adds up")} value={s.figure ?? ""} onChange={(x) => put({ figure: x || undefined })} options={[{ value: "", label: t("Number of cases") }, ...numbers]} />
        <Pick label={t("Counts the cases of")} value={s.of ?? ""} onChange={(x) => put({ of: x || undefined })} options={[{ value: "", label: t("This list") }, ...lists.map((l) => ({ value: l.id!, label: l.name }))]} />
        <Words label={t("Name of the total")} value={s.label} onChange={(x) => put({ label: x })} />
        <Words label={t("What the cases are called")} value={s.count} onChange={(x) => put({ count: x })} />
      </div>
      <Toggle label={t("Show a part of the total")} on={!!s.part} set={(x) => put({ part: x ? { label: { th: "เสร็จแล้ว", en: "Completed" }, where: [{ field: "status", op: "eq", value: "completed" }] } : undefined })} />
      {s.part && <div className="cl-sub"><div className="cx-2"><Words label={t("Name")} value={s.part.label} onChange={(x) => put({ part: { ...s.part!, label: x ?? "" } })} />
        <Words label={t("Words after the percentage")} usual={t("{n}% of the total").replace("{n}% ", "")} value={s.part.of} onChange={(x) => put({ part: { ...s.part!, of: x } })} /></div>
        <RuleList rules={s.part.where} fields={f.rules} onChange={(where) => put({ part: { ...s.part!, where: where ?? [] } })} /></div>}
      <div className="cx-2"><Pick label={t("One line for each")} value={how} onChange={(x) => put({ by: x === "stage" ? "stage" : undefined, groups: x === "groups" ? [] : undefined })} options={[NONE(), { value: "stage", label: t("Stage") }, { value: "groups", label: t("Group of your own") }]} /></div>
      {how === "groups" && <div className="cx-marks">{groups.map((g, i) => (
        <div key={i} className="cl-group">
          <TonePick value={g.color} onChange={(color) => one(i, { color })} label={tx(g.label)} />
          <div className="cx-2"><Words label={t("Name")} value={g.label} onChange={(x) => one(i, { label: x ?? "" })} /></div>
          <RuleList rules={g.where} fields={f.rules} add={t("when")} onChange={(where) => one(i, { where: where ?? [] })} />
          <button type="button" className="fb-x" aria-label={`${t("Remove")}: ${tx(g.label)}`} onClick={() => set(withoutGroup(v, i))}>×</button>
        </div>))}
        <button type="button" className="link small" onClick={() => put({ groups: [...groups, { label: { th: "กลุ่มใหม่", en: "New group" }, where: [] }] })}>+ {t("Group")}</button></div>}
    </>}
  </>);
}
