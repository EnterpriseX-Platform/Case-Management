"use client";
// Settings of the blocks that lead people on (number, list, notice, button,
// steps), and for every block who sees it and when.
import type { ReactNode } from "react";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import IconPick from "@lowcode/ui/IconPick";
import type { Dash } from "@lowcode/dashboards/model";
import { api, type ProcessDef, type Widget } from "@/lib/api";
import { part, tx, withPart, type Text } from "@lowcode/core/text";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { roleOptions } from "@/lib/rolenames";
import { ButtonsEdit, Seg } from "./PagePicks";

type P = { w: Widget; set: (p: Partial<Widget>) => void };
type Choice = { id: string; name: string; app: Text; sums?: string[]; words?: string[] };
const TONES = [["", "None"], ["blue", "Blue"], ["teal", "Teal"], ["green", "Green"], ["amber", "Amber"], ["red", "Red"]];
const Prop = ({ label, children }: { label: string; children: ReactNode }) => <div className="fb-prop"><span>{label}</span>{children}</div>;
const Day = ({ label, value, set }: { label: string; value?: string; set: (v?: string) => void }) => <Prop label={label}><DateInput value={value ?? ""} label={label} onChange={(v: string) => set(v || undefined)} /></Prop>;

/** The second figure of a tile: which one, what it is called, how many decimals. */
function Second({ w, set, lang, of }: P & { lang: "th" | "en"; of: { value: string; label: string }[] }) {
  const a = w.also, put = (p: NonNullable<Widget["also"]>) => set({ also: { ...a, ...p } });
  // "" is a figure of its own (how many cases), so without one needs a value
  return <><Prop label={t("Second figure")}><Dropdown options={[{ value: "-", label: t("None") }, ...of]} value={a ? a.figure ?? "" : "-"} onChange={(v) => (v === "-" ? set({ also: undefined }) : put({ figure: v }))} /></Prop>
    {a && <><label className="fb-prop"><span>{t("Words before it")}</span><input value={part(a.label, lang)} onChange={(x) => put({ label: withPart(a.label, lang, x.target.value) || undefined })} /></label>
      <Seg label="Decimals" of={[["", "Automatic"], ["0", "0"], ["2", "2"], ["4", "4"]] as const} value={(a.decimals === undefined ? "" : String(a.decimals)) as ""} onChange={(k: string) => put({ decimals: k === "" ? undefined : Number(k) })} /></>}</>;
}

/** Steps in a section are set at the side of the page editor, plain ones here: the way back and forth is the same. */
export const StepsLook = ({ w, set }: P) => <Seg label="How it looks" of={[["", "In a row"], ["plain", "A numbered list"]] as const} value={w.look === "plain" ? "plain" : ""} onChange={(k) => set({ look: k || undefined })} />;

export default function MoreProps({ w, set, lang = "th" }: P & { lang?: "th" | "en" }) {
  const list = w.widget === "list" || (w.widget === "tile" && w.source !== "dashboard"), dash = w.widget === "tile" && w.source === "dashboard";
  const { data: lists } = useLoad(() => (list ? api.get<Choice[]>("/api/case-lists/choices").catch(() => [] as Choice[]) : Promise.resolve(undefined)), [list]);
  const { data: boards } = useLoad(() => (dash ? api.get<Dash[]>("/api/dashboards").catch(() => [] as Dash[]) : Promise.resolve(undefined)), [dash]);
  const { data: types } = useLoad(() => (w.widget === "banner" ? api.get<ProcessDef[]>("/api/processes").catch(() => [] as ProcessDef[]) : Promise.resolve(undefined)), [w.widget]);
  const l = lists?.find((x) => x.id === w.ref), b = boards?.find((x) => (x.key ?? x.id) === w.ref);
  const figures = (b?.widgets ?? []).filter((x) => x.type === "figures" && x.id).flatMap((x) => (x.measures ?? []).map((m, i) => ({ value: `${x.id}|${i}`, label: [x.title, m.label].filter(Boolean).join(": "), hide: m.hide }))).filter((x) => !x.hide);
  const tone = (none: boolean) => <Prop label={t("Colour")}><div className="cx-dots" role="radiogroup" aria-label={t("Colour")}>{TONES.filter(([k]) => none || k).map(([k, n]) => { const on = (w.tone ?? (none ? "" : "blue")) === k; return <button key={k} type="button" role="radio" aria-checked={on} title={t(n)} aria-label={t(n)} className={`cx-dot hl-${k || "none"}` + (on ? " on" : "")} onClick={() => set({ tone: k || undefined })} />; })}</div></Prop>;
  const icon = <Prop label={t("Icon")}><div className="bp-ic"><IconPick value={w.icon} usual="" onChange={(x) => set({ icon: x })} />{w.icon && <button type="button" className="link small" onClick={() => set({ icon: undefined })}>{t("No icon")}</button>}</div></Prop>;
  const link = (label: string) => <label className="fb-prop"><span>{label}</span><input placeholder="https:// or /work" value={w.url ?? ""} onChange={(x) => set({ url: x.target.value || undefined })} /></label>;
  return <>
    {w.widget === "tile" && <Prop label={t("The number comes from")}><div className="fb-seg">{(["list", "dashboard"] as const).map((k) => <button key={k} type="button" className={(w.source ?? "list") === k ? "on" : ""} aria-pressed={(w.source ?? "list") === k} onClick={() => set({ source: k, ref: undefined, panel: undefined, figure: undefined, also: undefined })}>{t(k === "list" ? "List of cases" : "Dashboard")}</button>)}</div></Prop>}
    {list && <Prop label={t("List")}><Dropdown placeholder={t("Choose a list")} value={w.ref ?? ""} options={(lists ?? []).map((x) => ({ value: x.id, label: x.name, hint: tx(x.app) || t("Shared by a person") }))} onChange={(v) => set({ ref: v || undefined, figure: undefined, also: undefined, ...(w.widget === "tile" ? { source: "list" } : {}) })} />
      {lists?.length === 0 && <p className="small muted">{t("There is no list yet. Make one in the app under Menu and first page, or save one in the list of cases and share it.")}</p>}</Prop>}
    {w.widget === "tile" && list && !!l?.sums?.length && <Prop label={t("What is counted")}><Dropdown placeholder={t("Number of cases")} value={w.figure ?? ""} options={[{ value: "", label: t("Number of cases") }, ...l.sums.map((k, i) => ({ value: k, label: `${t("Total")}: ${l.words?.[i] ?? k}` }))]} onChange={(v) => set({ figure: v || undefined })} /></Prop>}
    {dash && <Prop label={t("Dashboard")}><Dropdown placeholder={t("Choose")} value={w.ref ?? ""} options={(boards ?? []).map((x) => ({ value: x.key ?? x.id!, label: x.name }))} onChange={(v) => set({ ref: v || undefined, panel: undefined, figure: undefined, also: undefined })} /></Prop>}
    {dash && b && (figures.length ? <Prop label={t("Which figure")}><Dropdown placeholder={t("Choose")} value={w.panel ? `${w.panel}|${w.figure ?? 0}` : ""} options={figures} onChange={(v: string) => { const [panel, figure] = v.split("|"); set({ panel: panel || undefined, figure, also: panel === w.panel ? w.also : undefined }); }} /></Prop> : <p className="small muted">{t("This dashboard has no key figures. Add a key figures table to it first.")}</p>)}
    {w.widget === "tile" && w.ref && <Second w={w} set={set} lang={lang} of={list ? [{ value: "", label: t("Number of cases") }, ...(l?.sums ?? []).map((k, i) => ({ value: k, label: `${t("Total")}: ${l?.words?.[i] ?? k}` }))]
      : figures.filter((x) => x.value.startsWith(`${w.panel}|`)).map((x) => ({ value: x.value.split("|")[1], label: x.label }))} />}
    {w.widget === "tile" && <Seg label="How it looks" of={[["", "Large figure"], ["figure", "Card with the figure in colour"]] as const} value={w.look === "figure" ? "figure" : ""} onChange={(k) => set({ look: k || undefined })} />}
    {w.widget === "steps" && <StepsLook w={w} set={set} />}
    {(w.widget === "steps" || w.widget === "dashboard") && <ButtonsEdit list={w.buttons} set={(x) => set({ buttons: x })} lang={lang} words />}
    {w.widget === "list" && <label className="fb-prop"><span>{t("Said when nothing is in it")}</span><input value={part(w.empty, lang)} placeholder={t("There is nothing here now.")} onChange={(x) => set({ empty: withPart(w.empty, lang, x.target.value) || undefined })} /></label>}
    {w.widget === "list" && <Prop label={t("Rows")}><div className="fb-seg">{[5, 8, 10, 20].map((n) => <button key={n} type="button" className={(w.count ?? 5) === n ? "on" : ""} onClick={() => set({ count: n })}>{n}</button>)}</div></Prop>}
    {w.widget === "list" && <Prop label={t("“Show all” opens")}><Dropdown value={w.all ?? ""} options={[{ value: "", label: t("This list") }, ...(lists ?? []).filter((x) => x.id !== w.ref).map((x) => ({ value: x.id, label: x.name, hint: tx(x.app) || undefined }))]} onChange={(v) => set({ all: v || undefined })} /></Prop>}
    {w.widget === "greeting" && <Seg label="How it looks" of={[["", "Card with the day"], ["plain", "Line on the page"]] as const} value={w.look === "plain" ? "plain" : ""} onChange={(k) => set({ look: k || undefined })} />}
    {w.widget === "list" && <Seg label="Number of cases in the heading" of={[["", "Shown"], ["plain", "Not shown"]] as const} value={w.look === "plain" ? "plain" : ""} onChange={(k) => set({ look: k || undefined })} />}
    {w.widget === "banner" && !w.round && w.look !== "call" && <Seg label="How it looks" of={[["", "Large type"], ["slim", "In one line with a border"]] as const} value={w.look === "slim" ? "slim" : ""} onChange={(k) => set({ look: k || undefined })} />}
    {w.widget === "banner" && <Prop label={t("Tells of the open round of")}><Dropdown options={[{ value: "", label: t("None") }, ...(types ?? []).map((p) => ({ value: p.key, label: p.name }))]} value={w.round ?? ""} onChange={(v) => set({ round: v || undefined, ...(v ? { due: undefined } : {}) })} /></Prop>}
    {w.widget === "banner" && <>{!w.round && <Day label={t("Last day (shows how many days are left)")} value={w.due} set={(due) => set({ due })} />}{link(t("Address of the button"))}{w.url && <label className="fb-prop"><span>{t("Text of the button")}</span><input value={w.alt ?? ""} placeholder={t("Open")} onChange={(x) => set({ alt: x.target.value || undefined })} /></label>}</>}
    {w.widget === "button" && link(t("Address it opens"))}
    {w.widget === "tile" && link(t("Opens (without an address: the list or dashboard itself)"))}
    {(w.widget === "tile" || w.widget === "banner") && tone(w.widget === "tile")}
    {["tile", "banner", "button"].includes(w.widget) && icon}
  </>;
}

/** Who sees a block and when. The server keeps it from everybody else. */
export function ShowTo({ w, set }: P) {
  const { data: roles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  if (w.widget === "form") return null; // a step without its form cannot be done
  const n = (w.roles?.length ? 1 : 0) + (w.from || w.until ? 1 : 0);
  return <details className="bp-show" open={n > 0 || undefined}><summary>{t("Who sees it, and when")}{n ? "" : <span className="muted small">, {t("everyone, always")}</span>}</summary>
    <Prop label={t("Show to these roles")}><Dropdown multiple placeholder={t("Everyone")} value={w.roles ?? []} options={roleOptions([...(roles ?? []), ...(w.roles ?? [])])} onChange={(v: string[]) => set({ roles: v.length ? v : undefined })} /></Prop>
    <Day label={t("Show from")} value={w.from} set={(from) => set({ from })} />
    <Day label={t("Show until")} value={w.until} set={(until) => set({ until })} />
    {w.from && w.until && w.until < w.from && <p className="err small">{t("It ends before it starts.")}</p>}
  </details>;
}
