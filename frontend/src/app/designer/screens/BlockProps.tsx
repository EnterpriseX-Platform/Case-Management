"use client";
// What can be set on a block of a page, in Thai and English.
import { useState } from "react";
import Dropdown from "@/components/Dropdown";
import { FileField } from "@/components/Files";
import { RichEdit } from "@/components/RichText";
import { api, Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useLoad } from "@/lib/useLoad";
import { Toggle } from "@/components/FieldParts";
import { dashFields, Subject } from "@/app/dashboards/fields";

type Item = NonNullable<Widget["items"]>[number];
const ITEMS: Record<string, { title: string; text: string; url?: string; add: string }> = {
  links: { title: "Name", text: "In short", url: "https:// or /work", add: "Add a link" },
  faq: { title: "Question", text: "Answer", add: "Add a question" },
  contact: { title: "What", text: "Shown as", url: "tel:, mailto: or https://", add: "Add a line" },
};
const TITLE = new Set(["heading", "links", "faq", "contact", "news", "iframe"]), TEXT = new Set(["heading", "markdown", "image"]);

/** ofCase: the page stands beside a case; process: of this type. */
export default function BlockProps({ w, set, ofCase, process }: { w: Widget; set: (p: Partial<Widget>) => void; ofCase?: boolean; process?: string }) {
  const [lang, setLang] = useState<"th" | "en">("th");
  const { data: dashboards } = useLoad(() => (w.widget === "dashboard" ? api.get<{ id: string; name: string }[]>("/api/dashboards") : Promise.resolve([])), [w.widget]);
  const en = lang === "en", list = ITEMS[w.widget], items = w.items ?? [];
  const put = (i: number, p: Partial<Item>) => set({ items: items.map((x, n) => (n === i ? { ...x, ...p } : x)) });
  const swap = (i: number, by: number) => { const x = items.slice(); [x[i], x[i + by]] = [x[i + by], x[i]]; set({ items: x }); };
  return <>
    {(TITLE.has(w.widget) || TEXT.has(w.widget)) && <div className="fb-seg nw-lang">{(["th", "en"] as const).map((x) => <button key={x} type="button" className={lang === x ? "on" : ""} aria-pressed={lang === x} onClick={() => setLang(x)}>{x === "th" ? "ไทย" : "English"}</button>)}</div>}
    {TITLE.has(w.widget) && <label className="fb-prop"><span>{t("Heading")}</span><input value={(en ? w.titleEn : w.title) ?? ""} onChange={(x) => set(en ? { titleEn: x.target.value || undefined } : { title: x.target.value || undefined })} /></label>}
    {w.widget === "markdown" ? <div className="fb-prop"><span>{t("Text")}</span><RichEdit label={t("Text")} rows={10} value={(en ? w.textEn : w.text) ?? ""} onChange={(v) => set(en ? { textEn: v || undefined } : { text: v })} /></div>
      : TEXT.has(w.widget) && <label className="fb-prop"><span>{t(w.widget === "image" ? "Text under the picture" : "In short")}</span><textarea rows={3} value={(en ? w.textEn : w.text) ?? ""} onChange={(x) => set(en ? { textEn: x.target.value || undefined } : { text: x.target.value || undefined })} /></label>}
    {w.widget === "image" && <>
      <div className="fb-prop"><span>{t("Picture")}</span><FileField multiple={false} value={w.image ? [w.image] : []} onChange={(v) => set({ image: v[0] })} /></div>
      <label className="fb-prop"><span>{t("What the picture shows")}</span><input value={w.alt ?? ""} onChange={(x) => set({ alt: x.target.value || undefined })} /></label>
      <p className="small muted">{t("Read aloud to people who cannot see it. Leave empty when it is only decoration.")}</p></>}
    {w.widget === "iframe" && <label className="fb-prop"><span>{t("Address")}</span><input placeholder="https://" value={w.url ?? ""} onChange={(x) => set({ url: x.target.value })} /></label>}
    {w.widget === "dashboard" && <div className="fb-prop"><span>{t("Dashboard")}</span><Dropdown options={(dashboards ?? []).map((d) => ({ value: d.id, label: d.name }))} value={w.ref ?? ""} onChange={(v) => set({ ref: v })} /></div>}
    {w.widget === "dashboard" && w.ref && ofCase && <OnlyCase w={w} set={set} process={process} />}
    {w.widget === "news" && <div className="fb-prop"><span>{t("How many")}</span><div className="fb-seg">{[3, 6, 9].map((n) => <button key={n} type="button" className={(w.count ?? 3) === n ? "on" : ""} onClick={() => set({ count: n })}>{n}</button>)}</div></div>}
    {list && <div className="bp-items">{items.map((x, i) => <div key={i} className="bp-item">
      <input aria-label={t(list.title)} placeholder={t(list.title)} value={(en ? x.titleEn : x.title) ?? ""} onChange={(v) => put(i, en ? { titleEn: v.target.value || undefined } : { title: v.target.value })} />
      <textarea rows={2} aria-label={t(list.text)} placeholder={t(list.text)} value={(en ? x.textEn : x.text) ?? ""} onChange={(v) => put(i, en ? { textEn: v.target.value || undefined } : { text: v.target.value })} />
      {list.url && <input aria-label={t("Address")} placeholder={list.url} value={x.url ?? ""} onChange={(v) => put(i, { url: v.target.value || undefined })} />}
      <div className="pk-add"><button type="button" className="link" disabled={!i} onClick={() => swap(i, -1)}>{t("Up")}</button><button type="button" className="link" disabled={i >= items.length - 1} onClick={() => swap(i, 1)}>{t("Down")}</button>
        <button type="button" className="link danger" onClick={() => set({ items: items.filter((_, n) => n !== i) })}>{t("Remove")}</button></div></div>)}
      <button type="button" className="btn-s" onClick={() => set({ items: [...items, {}] })}>{t(list.add)}</button></div>}
  </>;
}

type Pair = NonNullable<Widget["match"]>[number];
/** Which cases the figures are about: those whose field has the value the case of the page has. */
function OnlyCase({ w, set, process }: { w: Widget; set: (p: Partial<Widget>) => void; process?: string }) {
  const { data } = useLoad(() => api.get<Subject[]>("/api/dashboards/fields").catch(() => [] as Subject[]));
  const pairs = w.match ?? [];
  const put = (i: number, p: Partial<Pair>) => set({ match: pairs.map((x, n) => (n === i ? { ...x, ...p } : x)) });
  const common = [{ value: "number", label: t("Case number") }, { value: "fiscalYear", label: t("Budget year of the case") }];
  const fields = (of?: string) => [...common, ...dashFields(data ?? [], of, false).filter((f) => /^data\.[^.]+$/.test(f.value) && !["date", "bool", "boolean"].includes(f.type))];
  const there = fields(), here = fields(process);
  return <>
    <Toggle label={t("Only for this case")} on={pairs.length > 0} set={(v) => set({ match: v ? [{ field: "", from: "" }] : undefined })} />
    {pairs.map((x, i) => <div key={i} className="bp-item">
      <div className="fb-prop"><span>{t("Cases whose")}</span><Dropdown options={there} value={x.field} placeholder={t("Field")} onChange={(v) => put(i, { field: v, from: x.from || (here.some((f) => f.value === v) ? v : "") })} /></div>
      <div className="fb-prop"><span>{t("is the same as this case's")}</span><Dropdown options={here} value={x.from} placeholder={t("Field")} onChange={(v) => put(i, { from: v })} /></div>
      {pairs.length > 1 && <button type="button" className="link small danger" onClick={() => set({ match: pairs.filter((_, n) => n !== i) })}>{t("Remove")}</button>}</div>)}
    {pairs.length > 0 && <button type="button" className="link small" onClick={() => set({ match: [...pairs, { field: "", from: "" }] })}>+ {t("Condition")}</button>}
  </>;
}
