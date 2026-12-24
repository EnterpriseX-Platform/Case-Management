"use client";
// Cases whose text is like the one being written: under the field while it is
// filled in, and as a block for who reviews the case.
import { createContext, useContext, useEffect, useState } from "react";
import { Record } from "@lowcode/ui/Record";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import type { DataFieldDef, Field, Named, SimilarRule } from "@lowcode/core/types";
import { similarOf, type SimilarCase, type SimilarField } from "./sources";
import { statusLabel } from "@lowcode/core/format";
import { fiscal, t } from "@lowcode/core/i18n";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";


/** The work whose form is being filled in; without one nothing is compared. */
export const ComparedWork = createContext("");

function List({ cases }: { cases: SimilarCase[] }) {
  useOrgNames();
  return <ul className="sim">{cases.map((x) => <li key={x.number}>
    <b className={x.exact ? "sim-same" : ""}>{x.exact ? t("Same") : `${x.percent}%`}</b>
    <span><span className="sim-n">{x.name}</span><span className="small muted">{x.id ? <Record id={x.id} target="_blank">{x.number}</Record> : x.number}{x.organization && `, ${orgNames[x.organization] ?? x.organization}`}{x.year ? `, ${fiscal(x.year)}` : ""}{x.status && `, ${t(statusLabel[x.status] ?? x.status)}`}</span></span>
  </li>)}</ul>;
}

/** Under the field: asked shortly after the last key. */
export function SimilarHint({ f, v }: { f: Field; v: unknown }) {
  const work = useContext(ComparedWork);
  const text = typeof v === "string" ? v.trim() : "";
  const [found, setFound] = useState<{ text: string; cases: SimilarCase[] }>();
  useEffect(() => {
    if (!work || !f.similar || text.length < 4) { setFound(undefined); return; }
    let on = true;
    const id = setTimeout(() => {
      similarOf()?.like(work, f.key, text).then((cases) => on && setFound({ text, cases: cases ?? [] })).catch(() => on && setFound(undefined));
    }, 600);
    return () => { on = false; clearTimeout(id); };
  }, [work, f.key, f.similar, text]);
  if (!found?.cases.length) return <div role="status" />;
  const same = found.cases.some((x) => x.exact);
  return <div className="sim-b" role="status">
    <b>{t(same && f.similar?.exact === "refuse" ? "Another case has this text already. Change it before you send." : same ? "Another case has this text already" : "Cases that look alike")}</b>
    <List cases={found.cases} />
  </div>;
}

/** The same as a table, for a page that shows them at length. */
function Table({ cases }: { cases: SimilarCase[] }) {
  useOrgNames();
  return <div className="ro-scroll" tabIndex={0} role="group" aria-label={t("Cases that look alike")}><table className="tbl sim-t"><thead><tr><th>{t("Case no.")}</th><th>{t("Name")}</th><th>{t("Organisation")}</th><th>{t("Fiscal year")}</th><th className="r">{t("Likeness")}</th></tr></thead>
    <tbody>{cases.map((x) => <tr key={x.number}><td className="nw">{x.id ? <Record id={x.id} target="_blank">{x.number}</Record> : x.number}</td><td>{x.name}</td><td>{x.organization ? orgNames[x.organization] ?? x.organization : "-"}</td><td>{x.year ? fiscal(x.year) : "-"}</td><td className="r nw"><b className={x.exact ? "sim-same" : ""}>{x.exact ? t("Same") : `${x.percent}%`}</b></td></tr>)}</tbody></table></div>;
}

/** The block of a page: every compared answer of the case. */
export default function SimilarBlock({ caseId, table, title }: { caseId?: string; /** with how many there are in the heading */ table?: boolean; title?: string }) {
  const { data, error } = useLoad(() => Promise.resolve(caseId ? similarOf()?.of(caseId) : undefined), [caseId]);
  const n = (data ?? []).reduce((a, x) => a + x.cases.length, 0);
  if (table && n) return <div className="sim-b sim-full"><h3>{title || t("Cases that look alike")} {n} {t("items")}</h3>{data!.filter((x) => x.cases.length).map((x) => <section key={x.field}>{data!.length > 1 && <div className="small muted">{x.label}</div>}<Table cases={x.cases} /></section>)}</div>;
  return <div><h3>{title || t("Cases that look alike")}</h3>
    {error ? <div className="muted">{error}</div> : !data ? <div className="muted">{caseId ? "" : t("Cases with a like text are listed here.")}</div>
      : !data.length ? <div className="muted">{t("Nothing in this case is compared with others.")}</div>
        : data.map((x) => <section key={x.field} className="sim-f"><div className="small muted">{x.label}: {x.text}</div>{x.cases.length ? <List cases={x.cases} /> : <p>{t("No case looks alike")}</p>}</section>)}
  </div>;
}

/** The setting in the form builder. */
export function SimilarSettings({ f, apps, upd }: { f: Field; apps: Named[]; upd: (p: Partial<Field>) => void }) {
  const r = f.similar;
  const set = (p: Partial<SimilarRule>) => upd({ similar: { ...r!, ...p } });
  const more = r?.with ?? [];
  return <>
    <Toggle label={t("Compare with other cases")} on={!!r} set={(on) => upd({ similar: on ? { percent: 60 } : undefined })} />
    {r && <div className="sim-s">
      <p className="small muted">{t("While it is filled in, cases of the same type with a like text are shown under the field.")}</p>
      <label className="fb-prop"><span>{t("Alike from")} {r.percent ?? 60}%</span><input type="range" min={30} max={100} step={5} value={r.percent ?? 60} onChange={(x) => set({ percent: Number(x.target.value) })} /></label>
      <Toggle label={t("Only of the same organisation")} on={!!r.sameOrg} set={(v) => set({ sameOrg: v || undefined })} />
      <Toggle label={t("Only of the same year")} on={!!r.sameYear} set={(v) => set({ sameYear: v || undefined })} />
      <Toggle label={t("Refuse a text another case has already")} on={r.exact === "refuse"} set={(v) => set({ exact: v ? "refuse" : undefined })} />
      <div className="fb-prop"><span>{t("Also compare with other case types")}</span>
        {more.map((w, i) => <With key={i} w={w} same={f.key} apps={apps} set={(x) => set({ with: more.map((o, j) => (j === i ? x : o)) })} drop={() => set({ with: more.length > 1 ? more.filter((_, j) => j !== i) : undefined })} />)}
        <div className="pk-add"><button type="button" className="link" onClick={() => set({ with: [...more, { process: "", field: "" }] })}>+ {t("Add a case type")}</button></div>
      </div>
    </div>}
  </>;
}

function With({ w, same, apps, set, drop }: { w: { process: string; field: string }; same: string; apps: Named[]; set: (x: { process: string; field: string }) => void; drop: () => void }) {
  const [of, setOf] = useState<DataFieldDef[]>();
  useEffect(() => {
    if (!w.process) { setOf(undefined); return; }
    let on = true;
    Promise.resolve(similarOf()?.asks(w.process))
      .then((x) => on && setOf((x ?? []).filter((d) => ["text", "longtext", "textarea"].includes(d.type)))).catch(() => on && setOf([]));
    return () => { on = false; };
  }, [w.process]);
  // the question with the same name is the likely one
  useEffect(() => { if (of?.length && !w.field) set({ ...w, field: (of.find((x) => x.key === same) ?? of[0]).key }); }, [of]); // eslint-disable-line react-hooks/exhaustive-deps
  return <div className="sim-w">
    <Dropdown a={{ "aria-label": t("Case type") }} options={apps.map((a) => ({ value: a.key, label: a.name }))} value={w.process} placeholder={t("Case type")} onChange={(v) => set({ process: v, field: "" })} />
    <Dropdown a={{ "aria-label": t("Question") }} disabled={!w.process} options={(of ?? []).map((x) => ({ value: x.key, label: x.label || x.key }))} value={w.field} placeholder={t("Question")} onChange={(v) => set({ ...w, field: v })} />
    <button type="button" className="fb-x" aria-label={t("Remove")} onClick={drop}>×</button>
    {of && !of.length && <div className="ferr">{t("This case type has no text to compare with")}</div>}
  </div>;
}
