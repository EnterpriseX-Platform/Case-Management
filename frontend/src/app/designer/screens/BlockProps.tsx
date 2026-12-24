"use client";
// What can be set on a block of a page, in Thai and English.
import { useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import { FileField } from "@lowcode/forms/Files";
import IconPick from "@lowcode/ui/IconPick";
import { RichEdit } from "@lowcode/ui/RichText";
import { api, Widget } from "@/lib/api";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { Toggle } from "@lowcode/ui/Toggle";
import CaseBlockProps, { OF_CASE } from "./CaseBlockProps";
import LinkedProps from "./LinkedProps";
import MoreProps, { ShowTo } from "./MoreProps";
import { Seg } from "./PagePicks";
import type { Dash, Widget as Panel } from "@lowcode/dashboards/model";
import { dashFields, Subject } from "@lowcode/ui/RuleList";
import { FolderChoice } from "@/components/Documents";
import { type DocType } from "@/lib/documents";
import { type Plans } from "@/lib/activities";

type Item = NonNullable<Widget["items"]>[number];
const ITEMS: Record<string, { title: string; text: string; url?: string; add: string }> = {
  links: { title: "Name", text: "In short", url: "https:// or /work", add: "Add a link" },
  faq: { title: "Question", text: "Answer", add: "Add a question" },
  steps: { title: "Step", text: "In short", url: "https:// or /work", add: "Add a step" },
  contact: { title: "What", text: "Shown as", url: "tel:, mailto: or https://", add: "Add a line" },
};
const TITLE = new Set(["heading", "links", "faq", "contact", "news", "documents", "activities", "iframe", "dashboard", "list", "tile", "banner", "button", "steps", "greeting", "fields", "parts", "amount", "series", "attachments", "history", "similar", "records", "record"]), TEXT = new Set(["heading", "markdown", "image", "tile", "banner", "button", "greeting"]);

/** ofCase: the page stands beside a case; process: of this type. */
export default function BlockProps({ w, set, ofCase, process }: { w: Widget; set: (p: Partial<Widget>) => void; ofCase?: boolean; process?: string }) {
  const [lang, setLang] = useState<"th" | "en">("th");
  const { data: dashboards } = useLoad(() => (w.widget === "dashboard" ? api.get<Dash[]>("/api/dashboards") : Promise.resolve([])), [w.widget]);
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
    {w.widget === "dashboard" && <div className="fb-prop"><span>{t("Dashboard")}</span><Dropdown options={(dashboards ?? []).map((d) => ({ value: d.key ?? d.id!, label: d.name }))} value={w.ref ?? ""} onChange={(v) => set({ ref: v, panel: undefined, look: undefined })} /></div>}
    {w.widget === "dashboard" && w.ref && <OnePanel w={w} set={set} panels={(dashboards ?? []).find((d) => (d.key ?? d.id) === w.ref)?.widgets ?? []} />}
    {w.widget === "dashboard" && w.ref && ofCase && <OnlyCase w={w} set={set} process={process} />}
    {w.widget === "documents" && <DocFolders w={w} set={set} />}
    {w.widget === "activities" && <WhichCalendar w={w} set={set} />}
    {(w.widget === "news" || w.widget === "activities") && <div className="fb-prop"><span>{t("How many")}</span><div className="fb-seg">{[3, 6, 9].map((n) => <button key={n} type="button" className={(w.count ?? 3) === n ? "on" : ""} onClick={() => set({ count: n })}>{n}</button>)}</div></div>}
    {list && <div className="bp-items">{items.map((x, i) => <div key={i} className="bp-item">
      <input aria-label={t(list.title)} placeholder={t(list.title)} value={(en ? x.titleEn : x.title) ?? ""} onChange={(v) => put(i, en ? { titleEn: v.target.value || undefined } : { title: v.target.value })} />
      <textarea rows={2} aria-label={t(list.text)} placeholder={t(list.text)} value={(en ? x.textEn : x.text) ?? ""} onChange={(v) => put(i, en ? { textEn: v.target.value || undefined } : { text: v.target.value })} />
      {list.url && <input aria-label={t("Address")} placeholder={list.url} value={x.url ?? ""} onChange={(v) => put(i, { url: v.target.value || undefined })} />}
      {(w.widget === "links" || w.widget === "steps") && <div className="bp-ic"><IconPick value={x.icon} usual="" onChange={(icon) => put(i, { icon })} />
        {x.icon && <button type="button" className="link small" onClick={() => put(i, { icon: undefined })}>{t("No icon")}</button>}{w.widget === "links" && <FileField multiple={false} value={x.image ? [x.image] : []} onChange={(v) => put(i, { image: v[0] })} />}</div>}
      <div className="pk-add"><button type="button" className="link" disabled={!i} onClick={() => swap(i, -1)}>{t("Up")}</button><button type="button" className="link" disabled={i >= items.length - 1} onClick={() => swap(i, 1)}>{t("Down")}</button>
        <button type="button" className="link danger" onClick={() => set({ items: items.filter((_, n) => n !== i) })}>{t("Remove")}</button></div></div>)}
      <button type="button" className="btn-s" onClick={() => set({ items: [...items, {}] })}>{t(list.add)}</button></div>}
    {OF_CASE.has(w.widget) && <CaseBlockProps w={w} set={set} lang={lang} process={process} />}
    {["records", "record", "action"].includes(w.widget) && <LinkedProps key={w.widget} w={w} set={set} lang={lang} />}
    <MoreProps w={w} set={set} lang={lang} />
    <ShowTo w={w} set={set} />
  </>;
}

/** The whole dashboard, or one panel of it: drawn as there, or its figures one under the other. */
function OnePanel({ w, set, panels }: { w: Widget; set: (p: Partial<Widget>) => void; panels: Panel[] }) {
  const own = panels.filter((p) => p.id && p.type !== "query" && !p.row), one = own.find((p) => p.id === w.panel);
  return <>
    <div className="fb-prop"><span>{t("What is shown")}</span><Dropdown options={[{ value: "", label: t("The whole dashboard") }, ...own.map((p) => ({ value: p.id!, label: p.title || t("Panel") }))]} value={w.panel ?? ""} onChange={(v) => set({ panel: v || undefined, look: undefined })} /></div>
    {one && ["figures", "chart"].includes(one.type) && !one.splitBy && <Seg label="How it looks" of={[["", "As on the dashboard"], ["lines", "Lines of figures"]] as const} value={w.look === "lines" ? "lines" : ""} onChange={(k) => set({ look: k || undefined })} />}
  </>;
}

/** Which calendar the next activities come from. */
function WhichCalendar({ w, set }: { w: Widget; set: (p: Partial<Widget>) => void }) {
  const { data } = useLoad(() => api.get<Plans>("/api/calendars").then((x) => x.calendars).catch(() => []));
  return <div className="fb-prop"><span>{t("Calendar")}</span><Dropdown options={[{ value: "all", label: t("Every calendar the person sees") }, ...(data ?? []).map((p) => ({ value: p.id, label: p.name }))]} value={w.ref || "all"} onChange={(v) => set({ ref: !v || v === "all" ? undefined : v })} /></div>;
}

/** Which documents, in which folders. */
function DocFolders({ w, set }: { w: Widget; set: (p: Partial<Widget>) => void }) {
  const { data } = useLoad(() => api.get<DocType[]>("/api/documents/types").catch(() => [] as DocType[]));
  return data ? <><FolderChoice types={data} view={w.docs ?? {}} set={(docs) => set({ docs })} />
    <p className="small muted">{t("Each person finds only the files of cases they may see.")}</p></> : null;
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
