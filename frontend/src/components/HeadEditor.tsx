"use client";
// What the page of a case shows at the top and which tabs it has: the settings
// behind components/case/Head.tsx. Kept in the version.
import type { ReactNode } from "react";
import { inList } from "@/app/designer/screens/edit";
import { Moves } from "@/app/designer/screens/PagePicks";
import type { AskedField, CaseModel } from "@/lib/api";
import { oneRef, OWN, refOf, TABS, type CaseHead, type CaseTab, type HeadCard } from "@/lib/casehead";
import { t } from "@/lib/i18n";
import { roleOptions } from "@/lib/rolenames";
import { part, tx, withPart, type Text } from "@lowcode/core/text";
import Dropdown from "@lowcode/ui/Dropdown";
import IconPick from "@lowcode/ui/IconPick";
import { TonePick } from "@lowcode/ui/Tone";
import { Toggle } from "@lowcode/ui/Toggle";

type Opt = { value: string; label: string };
type P = { model: CaseModel; fields: AskedField[]; /** reports written as a document that are in use, by the name a definition holds */ reports: { id: string; name: string }[]; roles: string[]; lang: "th" | "en"; disabled: boolean; onChange: (p: Pick<CaseModel, "head" | "tabs">) => void };

/** Nothing set is no head at all: the page then is as it always was. */
function tidy(h: CaseHead): CaseHead | undefined {
  const x: CaseHead = { ...h };
  for (const k of ["tags", "facts", "cards", "strip"] as const) if (!x[k]?.length) delete x[k];
  if (!x.actions) delete x.actions;
  if (!x.print) delete x.print;
  return Object.keys(x).length ? x : undefined;
}

export default function HeadEditor({ model, fields, reports, roles, lang, disabled, onChange }: P) {
  const h = model.head ?? {}, put = (p: Partial<CaseHead>) => onChange({ head: tidy({ ...h, ...p }), tabs: model.tabs });
  const simple = fields.filter((f) => !f.columns?.length && f.type !== "file");
  const all: Opt[] = [...OWN.map((x) => ({ value: x.value, label: t(x.label) })), ...simple.map((f) => ({ value: refOf(f.key), label: f.label || f.key }))];
  const days: Opt[] = [...all.filter((x) => ["createdAt", "updatedAt", "dueAt"].includes(x.value)), ...simple.filter((f) => f.type === "date").map((f) => ({ value: refOf(f.key), label: f.label || f.key }))];
  const stages = model.stages.map((s) => ({ value: s.key, label: s.name }));
  const words = (v: Text | undefined, set: (x?: Text) => void, label: string, placeholder?: string) => <input value={part(v, lang)} disabled={disabled} maxLength={200} aria-label={t(label)} placeholder={placeholder ?? t(label)} onChange={(x) => set(withPart(v, lang, x.target.value) || undefined)} />;
  const field = (v: string | undefined, set: (k: string) => void, of = all, label = "Field") => <Dropdown options={of} value={oneRef(v)} disabled={disabled} placeholder={t("Choose a field")} a={{ "aria-label": t(label) }} onChange={(k) => set(k ?? "")} />;
  const tabs = model.tabs ?? [], setTabs = (x?: CaseTab[]) => onChange({ head: model.head, tabs: x?.length ? x : undefined });
  const card = (i: number, p: Partial<HeadCard>) => put({ cards: inList.set(h.cards, i, p) });
  const kind = (c: HeadCard) => (c.span ? "span" : c.from !== undefined || c.to !== undefined ? "days" : "field");
  return <>
    <Part title="Tags beside the state" items={h.tags} most={6} add="Add a tag" blank={{ field: "" }} off={disabled} set={(tags) => put({ tags })} name={(x) => all.find((o) => o.value === oneRef(x.field))?.label}
      row={(x, i) => <>{field(x.field, (field) => put({ tags: inList.set(h.tags, i, { field }) }))}{words(x.text, (text) => put({ tags: inList.set(h.tags, i, { text }) }), "Text, {} is the value")}</>} />
    <Part title="Facts under the title" items={h.facts} most={8} add="Add a fact" blank="" off={disabled} set={(facts) => put({ facts })} name={(x) => all.find((o) => o.value === oneRef(x))?.label}
      row={(x, i) => field(x, (k) => put({ facts: h.facts!.map((y, n) => (n === i ? k : y)) }))} />
    <Part title="Figures" items={h.cards} most={4} add="Add a figure" blank={{ field: "" } as HeadCard} off={disabled} set={(cards) => put({ cards })} name={(x) => tx(x.label) || all.find((o) => o.value === oneRef(x.field))?.label}
      row={(x, i) => <>
        <span className="he-ic"><IconPick value={x.icon} usual="" off={disabled} onChange={(icon) => card(i, { icon })} /><TonePick value={x.tone} label={tx(x.label) || t("Figure")} disabled={disabled} onChange={(tone) => card(i, { tone })} /></span>
        <Dropdown disabled={disabled} a={{ "aria-label": t("What it shows") }} value={kind(x)} options={[{ value: "field", label: t("One value") }, { value: "days", label: t("From one day until another") }, { value: "span", label: t("How long it is between two days") }]}
          onChange={(k) => put({ cards: h.cards!.map((y, n) => (n !== i ? y : { label: y.label, icon: y.icon, tone: y.tone, ...(k === "days" ? { from: "", to: "" } : k === "span" ? { span: ["", ""] } : { field: "" }) })) })} />
        {kind(x) === "field" ? field(x.field, (field) => card(i, { field })) : kind(x) === "days" ? <>{field(x.from, (from) => card(i, { from }), days, "From")}{field(x.to, (to) => card(i, { to }), days, "until")}</>
          : <>{field(x.span![0], (k) => card(i, { span: [k, x.span![1]] }), days, "From")}{field(x.span![1], (k) => card(i, { span: [x.span![0], k] }), days, "until")}</>}
        {words(x.label, (label) => card(i, { label }), "Name", t("Name, that of the field when empty"))}</>} />
    <Part title="Steps of the case" items={h.strip} most={12} add="Add a step" blank={{ label: "", stages: [] as string[] }} off={disabled} set={(strip) => put({ strip })} name={(x) => tx(x.label)}
      row={(x, i) => <>{words(x.label, (label) => put({ strip: inList.set(h.strip, i, { label: label ?? "" }) }), "Name of the step")}
        <Dropdown multiple disabled={disabled} options={stages.filter((s) => x.stages.includes(s.value) || !h.strip!.some((y) => y.stages.includes(s.value)))} value={x.stages} placeholder={t("Stages")} a={{ "aria-label": t("Stages") }} onChange={(v: string[]) => put({ strip: inList.set(h.strip, i, { stages: v }) })} /></>} />
    <section className="card"><h2>{t("Buttons")}</h2>
      <Toggle label={t("The work of the reader stands beside the title")} on={!!h.actions} disabled={disabled} set={(actions) => put({ actions })} />
      <div className="he-2"><div className="fb-prop"><span>{t("Document made of the case")}</span><Dropdown disabled={disabled} value={h.print?.report ?? "-"} options={[{ value: "-", label: t("None") }, ...reports.map((r) => ({ value: r.id, label: r.name })), ...(h.print && !reports.some((r) => r.id === h.print!.report) ? [{ value: h.print.report, label: t("A report that is not there or not in use") }] : [])]} onChange={(k) => put({ print: !k || k === "-" ? undefined : { report: k, label: h.print?.label } })} /></div>
        {h.print && <div className="fb-prop"><span>{t("Text of the button")}</span>{words(h.print.label, (label) => put({ print: { ...h.print!, label } }), "Text of the button", t("The name of the report"))}</div>}</div></section>
    <Part title="Tabs" items={tabs} most={TABS.length} add="Add a tab" blank={{ key: TABS.find((x) => !tabs.some((y) => y.key === x.value))?.value ?? "page" }} off={disabled} set={setTabs} name={(x) => tx(x.label) || t(TABS.find((y) => y.value === x.key)?.label ?? x.key)}
      extra={!tabs.length && !disabled && <button type="button" className="btn-s" onClick={() => setTabs(["page", "timeline", "data", "files", "talk", "related", "flow"].map((key) => ({ key })))}>{t("Begin with the usual tabs")}</button>}
      row={(x, i) => <>
        <Dropdown disabled={disabled} a={{ "aria-label": t("Tab") }} value={x.key} options={TABS.filter((y) => y.value === x.key || !tabs.some((z) => z.key === y.value)).map((y) => ({ value: y.value, label: t(y.label) }))} onChange={(key) => key && setTabs(inList.set(tabs, i, { key }))} />
        {words(x.label, (label) => setTabs(inList.set(tabs, i, { label })), "Name", t("The usual name"))}
        <Dropdown multiple disabled={disabled} a={{ "aria-label": t("Shown to the roles") }} options={roleOptions([...new Set([...roles, ...(x.roles ?? [])])])} value={x.roles ?? []} placeholder={t("All roles")} onChange={(v: string[]) => setTabs(inList.set(tabs, i, { roles: v.length ? v : undefined }))} />
        <Dropdown multiple disabled={disabled} a={{ "aria-label": t("Shown in the stages") }} options={stages} value={x.stages ?? []} placeholder={t("Any stage")} onChange={(v: string[]) => setTabs(inList.set(tabs, i, { stages: v.length ? v : undefined }))} /></>} />
  </>;
}

/** A list whose order one changes. */
function Part<T>({ title, items = [], most, add, blank, off, set, name, row, extra }: { title: string; items?: T[]; most: number; add: string; blank: T; off: boolean; set: (x: T[]) => void; name: (x: T) => string | undefined; row: (x: T, i: number) => ReactNode; extra?: ReactNode }) {
  return <section className="card"><h2>{t(title)}</h2>
    {items.length ? <ol className="he-l">{items.map((x, i) => <li key={i}><div className="he-r">{row(x, i)}</div>{!off && <Moves i={i} n={items.length} name={name(x) || t(title)} move={(by) => set(inList.move(items, i, by))} drop={() => set(inList.drop(items, i))} />}</li>)}</ol> : off && <p className="muted">{t("None")}</p>}
    {!off && <div className="bar">{items.length < most && <button type="button" className="btn-s" onClick={() => set([...items, blank])}>{t(add)}</button>}{extra}</div>}</section>;
}
