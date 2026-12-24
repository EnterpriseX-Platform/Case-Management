"use client";
// The calendar of activities: a year at a time, as a list, a month or bars.
import More from "@/components/More";
import { useEffect, useState } from "react";
import Dropdown from "@lowcode/ui/Dropdown";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";
import { useDialog } from "@lowcode/ui/useDialog";
import { Activity, inSpan, isLate, Plan, Plans, STATES, todayOf, yearOf, yearSpan } from "@/lib/activities";
import { api } from "@/lib/api";
import { fiscal, t } from "@/lib/i18n";
import { useSearchParams } from "@/lib/nav";
import { orgNames, useOrgNames } from "@lowcode/core/orgs";
import { useLoad } from "@lowcode/core/useLoad";
import { EditActivity, EditPlan, ReadExcel } from "./Edit";
import { GanttView, ListView, MonthView } from "./views";

const VIEWS = [["list", "List"], ["month", "Month"], ["year", "Bars over the year"]] as const;
type Open = { a?: Partial<Activity>; plan?: Partial<Plan>; excel?: boolean };

export default function CalendarPage() {
  const asked = useSearchParams().get("id");
  const [n, setN] = useState(0);
  const { data, error } = useLoad(() => api.get<Plans>(`/api/calendars${asked ? `?id=${encodeURIComponent(asked)}` : ""}`), [n, asked]);
  const [id, setId] = useState(asked ?? "");
  useEffect(() => setId(asked ?? ""), [asked]); // another calendar of the menu
  const [open, setOpen] = useState<Open>();
  const plan = data?.calendars.find((p) => p.id === id) ?? (asked && !id ? undefined : data?.calendars[0]);
  if (!data) return <Err e={error} />;
  return <Page title={plan?.name ?? t("Calendar of activities")} actions={<>
    {data.calendars.length > 1 && <Dropdown options={data.calendars.map((p) => ({ value: p.id, label: p.name }))} value={plan?.id ?? ""} onChange={(v) => v && setId(v)} />}
    <More>{plan?.mayManage && <button className="btn-s" onClick={() => setOpen({ plan })}>{t("Settings")}</button>}{data.mayAdd && plan && <button className="btn-s" onClick={() => setOpen({ plan: {} })}>{t("New calendar")}</button>}</More></>}>
    {plan?.about && <p className="muted">{plan.about}</p>}
    {plan ? <Year key={plan.id} plan={plan} /> : <Nothing title={t("No calendar yet")} actions={data.mayAdd && <button type="button" className="btn" onClick={() => setOpen({ plan: {} })}>{t("New calendar")}</button>}>
      {t(data.mayAdd ? "A calendar shows what the organisation plans in a year: rounds, deadlines, meetings. Give it groups and say who may change it." : "When a calendar is opened to you, its activities stand here.")}</Nothing>}
    {open?.plan && <EditPlan first={open.plan} onClose={() => setOpen(undefined)} onDone={(x) => { setOpen(undefined); setId(x ?? ""); setN(n + 1); }} />}
  </Page>;
}

function Year({ plan }: { plan: Plan }) {
  useOrgNames();
  const [n, setN] = useState(0);
  const { data, error } = useLoad(() => api.get<Activity[]>(`/api/calendars/${plan.id}/activities`), [plan.id, n]);
  const [year, setYear] = useState(yearOf(todayOf()));
  const [view, setView] = useState<(typeof VIEWS)[number][0]>("list");
  const [org, setOrg] = useState("");
  const [state, setState] = useState("");
  const [open, setOpen] = useState<Open>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  useEffect(() => { try { const v = localStorage.getItem("cm-calendar-view"); if (VIEWS.some(([k]) => k === v)) setView(v as typeof view); } catch { /* the list */ } }, []);
  const show = (v: typeof view) => { setView(v); try { localStorage.setItem("cm-calendar-view", v); } catch { /* not kept */ } };
  if (!data) return <Err e={error} />;
  const today = todayOf(), now = yearOf(today), years = Array.from(new Set([now - 1, now, now + 1, ...data.flatMap((a) => [yearOf(a.from), yearOf(a.to)])])).sort((a, b) => b - a);
  const all = data.filter((a) => inSpan(a, yearSpan(year)));
  const items = all.filter((a) => (!org || a.org === org) && (!state || (state === "late" ? isLate(a, today) : (a.status || "plan") === state)));
  const orgs = Array.from(new Set(all.map((a) => a.org).filter(Boolean))) as string[];
  const done = (m?: string) => { setOpen(undefined); setMsg(m); setN(n + 1); };
  const copy = async () => {
    if (!(await dlg.confirm(`${t("Copy the activities of")} ${fiscal(year)} ${t("to")} ${fiscal(year + 1)}?`, { ok: t("Copy"), body: t("Every date moves one year. Status and files are not copied. Activities copied before are left alone.") }))) return;
    api.post<{ copied: number }>(`/api/calendars/${plan.id}/copy-year`, { year }).then((x) => { setYear(year + 1); setE(undefined); done(`${t("Copied")}: ${x.copied}`); }).catch((x) => setE(x.message));
  };
  const props = { items, groups: plan.groups, year, mayEdit: plan.mayEdit, onOpen: (a: Activity) => setOpen({ a }) };
  return <>{dlg.node}
    <div className="ac-bar">
      <div className="fb-seg" role="group" aria-label={t("Show as")}>{VIEWS.map(([k, l]) => <button key={k} type="button" className={view === k ? "on" : ""} aria-pressed={view === k} onClick={() => show(k)}>{t(l)}</button>)}</div>
      <Dropdown options={years.map((y) => ({ value: String(y), label: `${t("Budget year")} ${fiscal(y)}` }))} value={String(year)} onChange={(v) => v && setYear(Number(v))} />
      {orgs.length > 1 && <Dropdown placeholder="All organisations" options={orgs.map((o) => ({ value: o, label: orgNames[o] ?? o }))} value={org} onChange={setOrg} />}
      <Dropdown placeholder="Every status" options={[{ value: "late", label: t("Past its date") }, ...STATES.map((s) => ({ value: s.value || "plan", label: t(s.label) }))]} value={state} onChange={setState} />
      <span className="fb-sp" />
      <button className="btn-s" disabled={!all.length} onClick={() => api.download(`/api/calendars/${plan.id}/xlsx?year=${year}`).catch((x) => setE(x.message))}>{t("Download Excel")}</button>
      {plan.mayEdit && <><button className="btn-s" onClick={() => setOpen({ excel: true })}>{t("Read from Excel")}</button>
        <button className="btn-s" disabled={!all.length} onClick={() => void copy()}>{t("Copy to next year")}</button>
        <button className="btn" onClick={() => setOpen({ a: {} })}>{t("Add activity")}</button></>}
    </div>
    <Err e={e} />{msg && <p className="small fb-ok" role="status">{msg}</p>}
    {!items.length && view !== "month" ? all.length ? <Nothing title={t("No activity fits these choices")} actions={<button type="button" className="btn-o" onClick={() => { setOrg(""); setState(""); }}>{t("Show all")}</button>} />
        : <Nothing title={t("Nothing planned in this year")} actions={plan.mayEdit && <><button type="button" className="btn" onClick={() => setOpen({ a: {} })}>{t("Add activity")}</button><button type="button" className="btn-s" onClick={() => setOpen({ excel: true })}>{t("Read from Excel")}</button></>}>{plan.mayEdit && t("Add the first activity, or read the whole year from a table.")}</Nothing>
      : view === "list" ? <ListView {...props} /> : view === "month" ? <MonthView key={year} {...props} /> : <GanttView {...props} />}
    {open?.a && <EditActivity plan={plan} first={open.a} onClose={() => setOpen(undefined)} onDone={() => done()} />}
    {open?.excel && <ReadExcel plan={plan} year={year} onClose={() => setOpen(undefined)} onDone={() => done(t("Saved"))} />}
  </>;
}
