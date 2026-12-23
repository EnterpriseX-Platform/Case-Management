"use client";
// The settings of a whole report: its questions, period, letterhead, paper,
// who gets it and when it is sent.
import { useRef, useState } from "react";
import { Toggle } from "@lowcode/ui/Toggle";
import Dropdown from "@lowcode/ui/Dropdown";
import { UsedIn, Versions } from "@/components/Kept";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { roleOptions } from "@/lib/rolenames";
import { orgOptions } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";
import { STATUS } from "@lowcode/dashboards/model";
import type { Subject } from "@lowcode/ui/RuleList";
import { Ask, Head, typesOf } from "../doc";
import type { ReportTemplate } from "../model";
import Schedule from "./Schedule";

const PERIODS = [
  { value: "now/f|now", label: "This budget year until today" }, { value: "now-1y/f|now/f", label: "The budget year before" }, { value: "now/M|now", label: "This month until today" }, { value: "now-1M/M|now/M", label: "Last month" },
  { value: "now-7d|now", label: "Last 7 days" }, { value: "now-30d|now", label: "Last 30 days" }, { value: "now-1y|now", label: "Last 12 months" },
];

export default function Settings({ r, live, dirty, subjects, set, onBack }: {
  r: ReportTemplate; /** as the server has it */ live: ReportTemplate; dirty: boolean; subjects: Subject[]; set: (p: Partial<ReportTemplate>) => void; onBack: (to: number, at: string) => void;
}) {
  const { data: roles } = useLoad(() => api.get<string[]>("/api/role-names").catch(() => [] as string[]));
  const { data: orgs } = useLoad(() => orgOptions().catch(() => []));
  const ask = (kind: Ask["kind"]) => r.ask?.find((a) => a.kind === kind);
  const turn = (kind: Ask["kind"], on: boolean) => { const rest = (r.ask ?? []).filter((a) => a.kind !== kind); set({ ask: on ? (["year", "org", "status"] as const).flatMap((k) => (k === kind ? [{ kind }] : rest.filter((a) => a.kind === k))) : rest }); };
  const put = (kind: Ask["kind"], p: Partial<Ask>) => set({ ask: r.ask!.map((a) => (a.kind === kind ? { ...a, ...p } : a)) });
  const year = ask("year"), org = ask("org"), status = ask("status");
  const types = typesOf(r), used = types.includes("") ? subjects : subjects.filter((s) => types.includes(s.key));
  return <>
    <h3>{t("The report")}</h3>
    <label className="fb-prop"><span>{t("Description")}</span><input value={r.description ?? ""} onChange={(x) => set({ description: x.target.value || undefined })} /></label>

    <h3>{t("Asked when it is run")}</h3>
    <Toggle label={t("Budget year")} on={!!year} set={(v) => turn("year", v)} />
    {year && <div className="fb-pad">
      <div className="fb-prop"><span>{t("Chosen at first")}</span><div className="fb-seg">{[["", "This year"], ["-1", "Last year"]].map(([v, l]) => <button key={v} type="button" className={(year.default ?? "") === v ? "on" : ""} aria-pressed={(year.default ?? "") === v} onClick={() => put("year", { default: v || undefined })}>{t(l)}</button>)}</div></div>
      <div className="fb-prop"><span>{t("The year means")}</span><Dropdown options={[{ value: "date", label: t("Dates from 1 October to 30 September") }, { value: "case", label: t("The budget year each case is about") }]} value={year.ofCase ? "case" : "date"} onChange={(v) => v && put("year", { ofCase: v === "case" || undefined })} /></div></div>}
    <Toggle label={t("Organisation")} on={!!org} set={(v) => turn("org", v)} />
    {org && <div className="fb-pad">
      <div className="fb-prop"><span>{t("Chosen at first")}</span><Dropdown options={[{ value: "mine", label: t("The organisation of who runs it") }, ...(orgs ?? [])]} value={org.default ?? ""} placeholder="All organisations" onChange={(v) => put("org", { default: v || undefined })} /></div>
      {used.map((s) => { const fs = s.fields.filter((f) => f.type === "org").map((f) => ({ value: f.key, label: f.label ?? f.key }));
        return <div key={s.key} className="fb-prop"><span>{t("Its field in")} {s.name}</span>{fs.length ? <Dropdown options={fs} value={org.fields?.[s.key] ?? ""} onChange={(v) => v && put("org", { fields: { ...org.fields, [s.key]: v } })} />
          : <span className="small late-t">{t("It has no field with an organisation, so none of its cases show when one is chosen.")}</span>}</div>; })}
      <p className="small muted">{t("The organisations under the chosen one count as well.")}</p></div>}
    <Toggle label={t("Status")} on={!!status} set={(v) => turn("status", v)} />
    {status && <div className="fb-pad"><div className="fb-prop"><span>{t("Chosen at first")}</span><Dropdown options={STATUS.slice(0, 3).map((x) => ({ value: x.value, label: t(x.label) }))} value={status.default ?? ""} placeholder="All" onChange={(v) => put("status", { default: v || undefined })} /></div></div>}

    <div className="fb-prop"><span>{t(year ? "Period of blocks that do not follow the questions" : "Period of the report")}</span>
      <Dropdown options={PERIODS.map((p) => ({ value: p.value, label: t(p.label) }))} value={`${r.from || "now/f"}|${r.to || "now"}`} onChange={(v: string) => { const [from, to] = v.split("|"); if (from) set({ from, to }); }} /></div>

    <h3>{t("Letterhead")}</h3>
    <Toggle label={t("Name and logo of the organisation at the top")} on={!!r.head} set={(v) => set({ head: v ? {} : undefined })} />
    {r.head && <Letterhead h={r.head} set={(head) => set({ head })} />}

    <h3>{t("Paper")}</h3>
    <div className="fb-prop"><span>{t("Direction")}</span><div className="fb-seg">{[false, true].map((x) => <button key={String(x)} type="button" className={!!r.wide === x ? "on" : ""} aria-pressed={!!r.wide === x} onClick={() => set({ wide: x || undefined })}>{t(x ? "Landscape" : "Portrait")}</button>)}</div></div>
    <div className="fb-prop"><span>{t("Language of dates and fixed words")}</span><div className="fb-seg">{(["th", "en"] as const).map((x) => <button key={x} type="button" className={(r.lang || "th") === x ? "on" : ""} aria-pressed={(r.lang || "th") === x} onClick={() => set({ lang: x === "en" ? x : undefined })}>{x === "th" ? "ไทย" : "English"}</button>)}</div></div>

    <h3>{t("Who gets it")}</h3>
    <div className="fb-prop"><span>{t("Shared with")}</span><Dropdown multiple placeholder="Only you" options={[{ value: "*", label: t("Everyone") }, ...roleOptions(roles ?? [])]} value={r.roles ?? []} onChange={(v: string[]) => set({ roles: v })} /></div>
    <p className="small muted">{t("Each reader sees only the cases they may see, so the numbers can differ from person to person.")}</p>
    <Schedule word r={r.schedule} onChange={(schedule) => set({ schedule })} canSend={!dirty && !!live.live && !live.draft} id={live.id!} />
    <Versions kind="report" id={live.id!} rev={live.rev} onBack={onBack} />
    <UsedIn kind="report" id={live.id!} />
  </>;
}

function Letterhead({ h, set }: { h: Head; set: (h: Head) => void }) {
  const file = useRef<HTMLInputElement>(null);
  const [bad, setBad] = useState(false);
  const read = (f?: File) => {
    if (!f) return;
    if (!/^image\/(png|jpeg)$/.test(f.type) || f.size > 500_000) { setBad(true); return; }
    const rd = new FileReader();
    rd.onload = () => { setBad(false); set({ ...h, picture: String(rd.result), bare: undefined }); };
    rd.readAsDataURL(f);
  };
  const kind = h.bare ? "none" : h.picture ? "own" : "org";
  return <>
    <div className="fb-prop"><span>{t("Picture")}</span>
      <div className="fb-seg">{[["org", "Our logo"], ["own", "Another"], ["none", "None"]].map(([v, l]) => <button key={v} type="button" className={kind === v ? "on" : ""} aria-pressed={kind === v} onClick={() => (v === "own" ? file.current?.click() : set({ ...h, picture: undefined, bare: v === "none" || undefined }))}>{t(l)}</button>)}</div>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      {h.picture && <div className="rb-pic"><img src={h.picture} alt="" /><button type="button" className="link small" onClick={() => file.current?.click()}>{t("Choose another")}</button></div>}
      <input ref={file} type="file" hidden accept="image/png,image/jpeg" onChange={(x) => { read(x.target.files?.[0]); x.target.value = ""; }} />
      <span className={"small " + (bad ? "late-t" : "muted")}>{t("PNG or JPEG of at most 500 KB. A logo in SVG shows on the screen, not in the files.")}</span></div>
    <label className="fb-prop"><span>{t("Name of the organisation")}</span><input value={h.org ?? ""} placeholder={t("As set for the system")} onChange={(x) => set({ ...h, org: x.target.value || undefined })} /></label>
    <label className="fb-prop"><span>{t("Line under it: unit, address")}</span><input value={h.unit ?? ""} onChange={(x) => set({ ...h, unit: x.target.value || undefined })} /></label>
  </>;
}
