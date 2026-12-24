"use client";
// What can be set on the blocks records, record and action. Everything is
// chosen: the table, what is done, the columns, and where a press leads.
import { useId } from "react";
import { api, type Screen, type Widget } from "@/lib/api";
import { keyOf } from "@/lib/href";
import { t } from "@/lib/i18n";
import { findOp, isButton, isSave, opName, type Linked, type LinkedBlock, type LinkedOp } from "@/lib/linked";
import { pageOpen, pickApp, useAppOf } from "@/lib/linkedapps";
import { usePathname } from "@/lib/nav";
import { part, tx, withPart, type Text } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";

const MAIN: Record<string, (o: LinkedOp) => boolean> = { records: (o) => o.does === "list", record: (o) => o.does === "open", action: isButton };

export default function LinkedProps({ w, set, lang }: { w: Widget; set: (p: Partial<Widget>) => void; lang: "th" | "en" }) {
  const page = pageOpen(usePathname()), { apps, sure, app, linked, loading, error } = useAppOf(page), { data: screens } = useLoad(async () => (await api.get<Screen[] | null>("/api/screens")) ?? []);
  const d: LinkedBlock = w.data ?? {}, fits = MAIN[w.widget] ?? (() => false), put = (p: Partial<LinkedBlock>) => set({ data: clean({ ...d, ...p }) });
  const at = findOp(linked, d.op) ?? findOp(linked, d.add), table = at?.table, tables = linked.filter((x) => x.ops.some(fits) || (w.widget === "record" && x.ops.some((o) => o.does === "add")));
  const named = (f: (o: LinkedOp) => boolean, x = table) => (x?.ops ?? []).filter(f).map((o) => ({ value: opName(x!, o), label: tx(o.name) || o.key }));
  const pages = (screens ?? []).filter((x) => x.kind === "portal").map((x) => ({ value: x.key, label: x.name })), gone = !loading && !!app && !!(d.op ?? d.add) && !at;
  // another table: nothing of the one before fits
  const choose = (x?: Linked) => { if (x) set({ data: clean(begin(x, w.widget)) }); };
  const columns = (keys: string[]) => (table?.columns ?? []).filter((c) => keys.includes(c.key)).map((c) => ({ value: c.key, label: tx(c.label) || c.key }));
  const open = table?.ops.find((o) => o.does === "open"), shown = w.widget === "records" ? at?.op.columns ?? [] : [...new Set([...(open?.columns ?? []), ...(table?.ops.filter((o) => o.does === "add" || isSave(o)).flatMap((o) => (o.inputs ?? []).map((i) => i.column)) ?? [])])];
  return <>
    {!sure && <Pick label={t("App")} options={apps} value={app} onChange={(v) => { if (v) pickApp(page, v); }} />}
    {error && <p className="ferr" role="alert">{error}</p>}
    {gone && <p className="ferr" role="alert">{t("Choose again")}: {d.op ?? d.add}</p>}
    {app && !loading && !tables.length && <p className="small muted">{t("No table of this app fits here.")}</p>}
    {tables.length > 0 && <Pick label={t("Linked table")} options={tables.map((x) => ({ value: x.key, label: tx(x.name) || x.key }))} value={table?.key} onChange={(v) => choose(tables.find((x) => x.key === v))} />}
    {table && <>
      {(w.widget === "action" || named(fits).length > 1) && <Pick label={t(w.widget === "action" ? "Action" : "Shows")} options={named(fits)} value={d.op} onChange={(op) => put({ op })} />}
      {w.widget !== "action" && <Columns all={columns(shown)} value={d.columns} onChange={(v) => put({ columns: v })} />}
      {w.widget === "records" && <>
        <Several label={t("Filters above the list")} options={columns(at?.op.filter ?? [])} value={d.filters} onChange={(filters) => put({ filters })} />
        <div className="fb-prop"><span>{t("Rows on a page")}</span><div className="fb-seg" role="group" aria-label={t("Rows on a page")}>{([10, 20, 50] as const).map((n) => <button key={n} type="button" aria-pressed={(d.size ?? 20) === n} className={(d.size ?? 20) === n ? "on" : ""} onClick={() => put({ size: n })}>{n}</button>)}</div></div>
        {open && <Pick label={t("A press on a row opens")} options={pages} value={d.open?.page} none onChange={(p) => put({ open: p ? { page: p } : undefined })} />}
        <Pick label={t("Button above the list")} options={named((o) => o.does === "add")} value={d.add} none onChange={(add) => put({ add: add || undefined, addPage: add ? d.addPage ?? d.open?.page : undefined, label: add ? d.label : undefined })} />
        {d.add && <><Pick label={t("The button opens")} options={pages} value={d.addPage} onChange={(addPage) => put({ addPage })} /><Label label={t("On the button")} value={d.label} usual={tx(findOp(linked, d.add)?.op.name)} onChange={(label) => put({ label })} /></>}
        <Acts lang={lang} all={named(isButton)} value={d.acts ?? []} onChange={(acts) => put({ acts })} />
        <Label label={t("Said when there is nothing")} value={w.empty} usual={t("There is nothing here now.")} onChange={(empty) => set({ empty })} />
      </>}
      {w.widget === "record" && <>
        <Pick label={t("Adding")} options={named((o) => o.does === "add")} value={d.add} none onChange={(v) => put({ add: v || undefined })} />
        <Pick label={t("Changing")} options={named(isSave)} value={d.save} none onChange={(v) => put({ save: v || undefined })} />
        <Pick label={t("Removing")} options={named((o) => o.does === "remove")} value={d.remove} none onChange={(v) => put({ remove: v || undefined })} />
        {(d.add || d.save) && <Label label={t("On the button")} value={d.label} usual={tx(findOp(linked, d.save ?? d.add)?.op.name)} onChange={(label) => put({ label })} />}
      </>}
      {w.widget === "action" && <>
        <Label label={t("On the button")} value={d.label} usual={tx(at?.op.name)} onChange={(label) => put({ label })} />
        <Label label={t("Asked first")} value={d.ask} onChange={(ask) => put({ ask })} />
        <Toggle label={t("Shown as a warning")} on={w.tone === "red"} set={(on) => set({ tone: on ? "red" : undefined })} />
      </>}
      {(w.widget === "action" || (w.widget === "record" && (d.add || d.save || d.remove))) && <>
        <div className="fb-prop"><span>{t("When it is done")}</span><div className="fb-seg" role="group" aria-label={t("When it is done")}>{([["stay", "Stay here"], ["back", "Go back"], ["page", "Open a page"]] as const).map(([go, l]) => <button key={go} type="button" aria-pressed={(d.after?.go ?? "stay") === go} className={(d.after?.go ?? "stay") === go ? "on" : ""} onClick={() => put({ after: go === "page" ? { go, page: d.after?.page } : { go } })}>{t(l)}</button>)}</div></div>
        {d.after?.go === "page" && <Pick label={t("Page")} options={pages.filter((x) => x.value !== keyOf("screen", page))} value={d.after.page} onChange={(p) => put({ after: { go: "page", page: p } })} />}
      </>}
    </>}
  </>;
}

const said = (x: Text | undefined, l: "th" | "en", v: string): Text | undefined => { const n = withPart(x, l, v); return part(n, "th") || part(n, "en") ? n : undefined; };
/** Without what is not set, so that nothing stands in the page that says nothing. */
const clean = (d: LinkedBlock): LinkedBlock => Object.fromEntries(Object.entries(d).filter(([, v]) => v !== undefined && v !== "" && !(Array.isArray(v) && !v.length))) as LinkedBlock;
/** A table that was just chosen: what most people want of it. */
function begin(x: Linked, widget: string): LinkedBlock {
  const name = (f: (o: LinkedOp) => boolean) => { const o = x.ops.find(f); return o && opName(x, o); }, fits = MAIN[widget], list = x.ops.find((o) => o.does === "list");
  if (widget === "records") return { op: name(fits), columns: (list?.columns ?? []).slice(0, 7), size: 20, filters: (list?.filter ?? []).slice(0, 3) };
  return widget === "record" ? { op: name(fits), add: name((o) => o.does === "add"), save: name(isSave), remove: name((o) => o.does === "remove"), after: { go: "stay" } } : { op: name(fits), after: { go: "stay" } };
}

function Pick({ label, options, value, onChange, none }: { label: string; options: { value: string; label: string }[]; value?: string; onChange: (v: string) => void; /** it can be left out */ none?: boolean }) {
  const lost = !!value && !options.some((x) => x.value === value);
  if (!options.length && !value) return null;
  return <div className="fb-prop"><span>{label}</span><Dropdown required={!none} a={{ "aria-label": label }} placeholder={none ? "None" : "Choose"} options={options} value={lost ? "" : value ?? ""} onChange={(v: string) => onChange(v)} />{lost && <span className="ferr">{t("Choose again")}: {value}{none && <> <button type="button" className="link small" onClick={() => onChange("")}>{t("Remove")}</button></>}</span>}</div>;
}
function Several({ label, options, value, onChange }: { label: string; options: { value: string; label: string }[]; value?: string[]; onChange: (v: string[]) => void }) {
  if (!options.length && !value?.length) return null;
  return <div className="fb-prop"><span>{label}</span><Dropdown multiple a={{ "aria-label": label }} placeholder="None" options={options} value={value ?? []} onChange={onChange} /></div>;
}
/** The columns in their order; none chosen shows all of them. */
function Columns({ all, value, onChange }: { all: { value: string; label: string }[]; value?: string[]; onChange: (v?: string[]) => void }) {
  const on = value?.length ? value : all.map((x) => x.value), move = (i: number, by: number) => { const n = [...on]; [n[i], n[i + by]] = [n[i + by], n[i]]; onChange(n); };
  return <div className="fb-prop"><span>{t("Columns")}</span><Dropdown multiple a={{ "aria-label": t("Columns") }} options={all} value={on} onChange={(v: string[]) => onChange(v.length ? v : undefined)} />
    <ol className="ox-order">{on.map((k, i) => { const label = all.find((x) => x.value === k)?.label; return <li key={k}><span className={label ? undefined : "ferr"}>{label ?? `${t("Choose again")}: ${k}`}</span>
      <button type="button" className="pk-x" disabled={!i} aria-label={`${t("Move up")}: ${label ?? k}`} onClick={() => move(i, -1)}>↑</button><button type="button" className="pk-x" disabled={i === on.length - 1} aria-label={`${t("Move down")}: ${label ?? k}`} onClick={() => move(i, 1)}>↓</button></li>; })}</ol></div>;
}
/** Words in both languages; usual: what stands there when nothing is written. */
function Label({ label, value, usual, onChange }: { label: string; value?: Text; usual?: string; onChange: (v?: Text) => void }) {
  const id = useId();
  return <div className="fb-prop" role="group" aria-labelledby={id}><span id={id}>{label}</span>{(["th", "en"] as const).map((l) => <input key={l} lang={l} aria-label={`${label} (${l === "th" ? "ไทย" : "English"})`} placeholder={usual || (l === "th" ? "ไทย" : "English")} value={part(value, l)} onChange={(x) => onChange(said(value, l, x.target.value))} />)}</div>;
}
/** Buttons in each row. */
function Acts({ all, value, lang, onChange }: { lang: "th" | "en"; all: { value: string; label: string }[]; value: NonNullable<LinkedBlock["acts"]>; onChange: (v: LinkedBlock["acts"]) => void }) {
  const one = (i: number, p: Partial<typeof value[number]>) => onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x))), left = all.filter((x) => !value.some((y) => y.op === x.value));
  if (!all.length && !value.length) return null;
  return <div className="bp-items">{value.map((x, i) => { const usual = all.find((y) => y.value === x.op)?.label; return <div key={x.op} className="bp-item"><b>{usual ?? `${t("Choose again")}: ${x.op}`}</b>
    <input lang={lang} aria-label={t("On the button")} placeholder={usual ?? t("On the button")} value={part(x.label, lang)} onChange={(y) => one(i, { label: said(x.label, lang, y.target.value) })} />
    <input lang={lang} aria-label={t("Asked first")} placeholder={t("Asked first")} value={part(x.ask, lang)} onChange={(y) => one(i, { ask: said(x.ask, lang, y.target.value) })} />
    <Toggle label={t("Shown as a warning")} on={x.tone === "red"} set={(on) => one(i, { tone: on ? "red" : undefined })} />
    <div className="pk-add"><button type="button" className="link danger" onClick={() => onChange(value.filter((_, j) => j !== i))}>{t("Remove")}</button></div></div>; })}
    {left.length > 0 && <Dropdown placeholder="Add a button to each row" a={{ "aria-label": t("Add a button to each row") }} options={left} value="" onChange={(op: string) => { if (op) onChange([...value, { op }]); }} />}</div>;
}
