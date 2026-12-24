"use client";
// Lists of cases that belong to the app: tabs of its case list, entries of its
// menu and blocks of its pages; and the year the app works by.
import { useMemo, useState } from "react";
import CaseTable, { Note } from "@lowcode/tables/CaseTable";
import Dropdown from "@lowcode/ui/Dropdown";
import CaseListSettings, { useListFields, withGroups } from "@lowcode/tables/CaseListSettings";
import { ruleWords, type Subject } from "@lowcode/ui/RuleList";
import { Err, Field } from "@/components/ui";
import { Toggle } from "@lowcode/ui/Toggle";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import CaseCards from "@lowcode/tables/CaseCards";
import ListBand from "@lowcode/tables/ListBand";
import { DEFAULT_COLUMNS, type Answer, type CaseView, type SavedList } from "@lowcode/tables/caselist";
import { fiscal, t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import type { Shared } from "./page";

const A = "abcdefghijklmnopqrstuvwxyz0123456789"; // an id as the server makes them: a letter first
const newId = () => Array.from(crypto.getRandomValues(new Uint32Array(24)), (n, i) => A[n % (i ? 36 : 26)]).join("");

export function ListsCard({ c, edit, readOnly }: Shared) {
  const lists = c.lists ?? [], [at, setAt] = useState<string>();
  const { data: all } = useLoad(() => api.get<Subject[]>("/api/case-lists/fields").catch(() => [] as Subject[]));
  const { data: shared } = useLoad(() => api.get<{ lists: SavedList[] }>("/api/case-lists").then((x) => x.lists.filter((l) => l.from !== "app")).catch(() => [] as SavedList[]));
  const parts = (c.parts ?? []).map((p) => p.process).join();
  const subjects = useMemo(() => (all ?? []).filter((s) => parts.split(",").includes(s.key)), [all, parts]);
  const fields = useListFields(subjects);
  const roles = (c.roles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key }));
  const put = (id: string, x: Partial<CaseView>) => edit((n) => ({ ...n, lists: (n.lists ?? []).map((l) => (l.id === id ? { ...l, ...x } : l)) }));
  const add = (v: CaseView) => { const id = newId(); edit((n) => ({ ...n, lists: [...(n.lists ?? []), { ...v, id, kind: "cases" }] })); setAt(id); };
  const used = (id: string) => (c.menu ?? []).some((m) => (m.kind === "list" && m.ref === id) || m.count === id);
  const words = (v: CaseView) => [v.scope === "mine" ? t("Opened by the person") : v.scope === "org" ? t("Of the person's organisation") : v.scope === "held" ? t("The person has work in") : "", v.answered ? t("The person has given points or a vote") : "", v.q ? `“${v.q}”` : "", ...(v.filters ?? []).map((r) => ruleWords(r, withGroups(fields, v.summary).rules))].filter(Boolean).join(", ") || t("All cases of the app");
  return (
    <section className="card" id="lists">
      <h3>{t("Lists of cases")}</h3>
      <p className="small muted">{t("A list is a view of the cases: which ones, with which columns, totals and colours. People find it as a tab of the case list; put it in the menu or on a page too.")}</p>
      {lists.map((v) => (
        <div key={v.id} className={"cx-li" + (at === v.id ? " on" : "")}>
          <div className="cx-lh"><button type="button" className="cx-lb" aria-expanded={at === v.id} onClick={() => setAt(at === v.id ? undefined : v.id)}><b>{v.name || t("Without a name")}</b><span className="small muted">{words(v)}</span></button>
            {!readOnly && !used(v.id!) && <button type="button" className="link small" onClick={() => edit((n) => { let k = (n.menu ?? []).length + 1; while (n.menu?.some((m) => m.key === `m${k}`)) k++; return { ...n, menu: [...(n.menu ?? []), { key: `m${k}`, kind: "list", ref: v.id, count: "own", label: { th: v.name, en: v.nameEn ?? "" } }] }; })}>+ {t("Put it in the menu")}</button>}
            {!readOnly && <button type="button" className="pk-x" aria-label={`${t("Remove")}: ${v.name}`} disabled={used(v.id!)} title={used(v.id!) ? t("A menu entry uses it") : undefined} onClick={() => edit((n) => ({ ...n, lists: n.lists?.filter((l) => l.id !== v.id) }))}>×</button>}</div>
          {at === v.id && <fieldset className="cx-le" disabled={readOnly}>
            <div className="row2"><Field label={`${t("Name of the list")} (ไทย)`}><input value={v.name} onChange={(x) => put(v.id!, { name: x.target.value })} /></Field><Field label={`${t("Name of the list")} (English)`}><input value={v.nameEn ?? ""} onChange={(x) => put(v.id!, { nameEn: x.target.value || undefined })} /></Field></div>
            <div className="row2"><div className="fld"><span className="fld-l">{t("Who sees it")}</span><Dropdown multiple disabled={readOnly} placeholder="Everyone in the app" value={v.roles ?? []} options={roles} onChange={(x: string[]) => put(v.id!, { roles: x.length ? x : undefined })} /></div>
              <div className="fld"><span className="fld-l">&nbsp;</span><Toggle label={t("Opens first for them")} on={!!v.default} disabled={readOnly} set={(x) => put(v.id!, { default: x || undefined })} /></div></div>
            <CaseListSettings v={v} set={(x) => put(v.id!, x)} subjects={subjects} lists={lists.filter((l) => l.id !== v.id)} />
            <Sample v={v} process={subjects.map((x) => x.key)} />
          </fieldset>}
        </div>))}
      {!lists.length && <p className="empty muted">{t("No list yet. The case list then shows all cases with the usual columns.")}</p>}
      {!readOnly && <div className="cx-add2"><button type="button" className="link" onClick={() => add({ name: t("New list"), columns: DEFAULT_COLUMNS })}>+ {t("List")}</button>
        {!!shared?.length && <Dropdown placeholder={t("Copy a list made in the case list")} value="" options={shared.map((x) => ({ value: x.id, label: x.name }))} onChange={(id) => { const x = shared.find((y) => y.id === id); if (x) { const { id: _i, owner: _o, from: _f, mayEdit: _m, shared: _s, default: _d, roles: _r, nameEn: _n, set: _t, ...look } = x; add(look); } }} />}</div>}
    </section>
  );
}

/** The list with cases there are now, as the builder sees them. */
function Sample({ v, process }: { v: CaseView; process: string[] }) {
  // the case types of the app are a condition of the list itself: the summary and the choices keep to them too
  const filters = [...(v.filters ?? []), ...(process.length ? [{ field: "processKey", op: "in", value: process.join(",") }] : [])];
  const body = JSON.stringify({ ...v, id: undefined, name: v.name || "x", size: 5, band: true, filters });
  const { data: a, error } = useLoad(() => api.post<Answer>("/api/case-lists/cases", JSON.parse(body)), [body]);
  return <div className="cx-sample"><span className="fld-l">{t("What it shows now")}</span><Err e={error} /><Note text={a?.note} />{a?.band && v.summary && <ListBand b={a.band} s={v.summary} />}{a && (a.total ? <>{v.look === "cards" && a.card ? <CaseCards a={a} /> : <CaseTable a={a} dense />}<div className="small muted">{a.total.toLocaleString()} {t("cases")}</div></> : <p className="muted small">{t("No case fits yet. It can still be published.")}</p>)}</div>;
}

export function PeriodCard({ c, edit, readOnly }: Shared) {
  const p = c.period, now = new Date(), year = p?.by === "calendarYear" ? now.getFullYear() : now.getFullYear() + (now.getMonth() >= 9 ? 1 : 0);
  return (
    <section className="card">
      <h3>{t("The year")}</h3>
      <Toggle label={t("The app works by year")} on={!!p} disabled={readOnly} set={(x) => edit((n) => ({ ...n, period: x ? { by: "fiscalYear" } : undefined }))} />
      <p className="small muted">{t("People choose the year at the top of the page. Lists, the dashboards on pages and the numbers in the menu follow it; work waiting is always shown.")}</p>
      {p && <div className="row2">
        <div className="fld"><span className="fld-l">{t("Which year")}</span><Dropdown disabled={readOnly} value={p.by} options={[{ value: "fiscalYear", label: t("Budget year (from 1 October)") }, { value: "calendarYear", label: t("Calendar year (from 1 January)") }]} onChange={(by) => by && edit((n) => ({ ...n, period: { ...n.period, by } }))} /></div>
        <div className="fld"><span className="fld-l">{t("Opens in")}</span><Dropdown disabled={readOnly} value={String(p.ahead ?? 0)} options={[0, 1, -1].map((x) => ({ value: String(x), label: `${t(x === 0 ? "This year" : x > 0 ? "Next year" : "Last year")} (${fiscal(year + x)})` }))} onChange={(x) => edit((n) => ({ ...n, period: { by: n.period?.by ?? "fiscalYear", ahead: Number(x) || undefined } }))} /></div></div>}
    </section>
  );
}
