"use client";
// Cases the clock opens: for each case type rules that say when, for whom and
// with which first answers. A rule counts at once, without a new version, but
// opens nothing until it is switched on.
import { useEffect, useState } from "react";
import Link from "@/components/TLink";
import { Empty, Err, Field, Page } from "@/components/ui";
import { api, type AskedField, type Version } from "@/lib/api";
import { dayWords, forWords, months, newClock, nextWords, SHIFTS, sightOf, weekdays, whenWords, without, withRule, type ClockRow, type ClockRule, type ClockTried, type ClockWhen } from "@/lib/clock";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { has, useSession } from "@/lib/useSession";
import { dt } from "@lowcode/core/format";
import type { ChoiceList } from "@lowcode/core/host";
import { orgOptions } from "@lowcode/core/orgs";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { said } from "@lowcode/core/said";
import type { Field as FormField } from "@lowcode/core/types";
import { useLoad } from "@lowcode/core/useLoad";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import ListChoice from "@lowcode/ui/ListChoice";
import { Toggle } from "@lowcode/ui/Toggle";
import { useDialog } from "@lowcode/ui/useDialog";
import { useUnsaved } from "@lowcode/ui/useUnsaved";

const e64 = encodeURIComponent;

export default function ClockPage() {
  const { data, error, reload } = useLoad(() => api.get<ClockRow[]>("/api/clock-plans"));
  const [key, setKey] = useState(""), [q, setQ] = useState("");
  useEffect(() => { setKey(new URLSearchParams(location.search).get("type") ?? ""); }, []);
  const row = data?.find((x) => x.process === key) ?? (key ? data?.find((x) => x.processId === key) : undefined);
  if (row) return <Plan key={row.process} row={row} back={() => setKey("")} saved={reload} />;
  const hit = (data ?? []).filter((x) => !q.trim() || x.name.toLowerCase().includes(q.trim().toLowerCase()));
  return <Page title={t("Cases opened by the clock")}>
    <Err e={error} />
    {(data?.length ?? 0) > 8 && <div className="filters"><input type="search" placeholder={t("Search")} aria-label={t("Search")} value={q} onChange={(x) => setQ(x.target.value)} /></div>}
    {data && <div className="tbl-fit"><table className="tbl rd-list">
      <thead><tr><th>{t("Case type")}</th><th>{t("Next")}</th><th>{t("Last")}</th><th className="num">{t("Could not be opened")}</th></tr></thead>
      <tbody>{hit.map((x) => { const s = sightOf(x); return <tr key={x.process}>
        <td><button type="button" className="link" onClick={() => setKey(x.process)}>{x.name}</button></td>
        <td className="nw">{s.next ? dt(s.next) : "–"}</td><td className="nw">{dayWords(s.last)}</td><td className="num">{s.failed || "–"}</td></tr>; })}</tbody>
    </table></div>}
    {data && !hit.length && <Empty>{t("Nothing found")}</Empty>}
  </Page>;
}

/** The rule being written; was: the one it takes the place of. */
type Draft = { now: ClockRule; was?: ClockRule; touched?: boolean };

function Plan({ row, back, saved }: { row: ClockRow; back: () => void; saved: () => void }) {
  const ro = !row.mayEdit, me = useSession(), dlg = useDialog();
  const [cur, setCur] = useState<Draft>(), [e, setE] = useState<string>(), [ok, setOk] = useState(""), [busy, setBusy] = useState(false);
  const { data: lists } = useLoad(() => api.get<ChoiceList[]>("/api/lists").catch(() => [] as ChoiceList[]));
  const guard = useUnsaved(!!cur?.touched), url = `/api/clock-plans/${e64(row.process)}`;
  const listName = (k?: string) => lists?.find((x) => x.key === k)?.name ?? "";
  const start = (d?: Draft) => { setCur(d); setE(undefined); setOk(""); };
  const put = async (rules: ClockRule[], text: string) => {
    setBusy(true); setE(undefined); setOk("");
    try { await api.put(url, { rev: row.rev, rules }); setCur(undefined); setOk(text); saved(); } catch (x) { setE(said(x)); } finally { setBusy(false); }
  };
  // the owner of an app sets rules for that app only
  const fresh = (r: ClockRule): Draft => ({ now: { ...r, app: has(me, "cm:admin") ? undefined : row.apps?.[0]?.key } });
  const turn = async (r: ClockRule) => {
    if (r.on) return put(withRule(row.rules, r, { ...r, on: false }), t("Switched off"));
    setBusy(true); setE(undefined); setOk("");
    let x: ClockTried;
    try { x = await api.post<ClockTried>(`${url}/try`, { rule: { ...r, on: true } }); } catch (y) { setE(said(y)); return; } finally { setBusy(false); }
    if (x.error) { setE(say(x.error)); return; }
    const yes = await dlg.confirm(`${t("Switch on")}: ${r.name}`, { ok: t("Switch on"), body: <dl className="kv"><dt>{t("Next")}</dt><dd>{dt(x.moments?.[0])}</dd><dt>{t("Number of cases")}</dt><dd>{x.total}</dd></dl> });
    if (yes) put(withRule(row.rules, r, { ...r, on: true }), t("Switched on"));
  };
  const drop = async (r: ClockRule) => { if (await dlg.confirm(t("Remove this rule?"), { ok: t("Remove"), danger: true, body: <p>{r.name}</p> })) put(withRule(row.rules, r), t("Removed")); };
  const open = without(row);
  return <Page title={row.name} actions={<button type="button" className="btn-o" disabled={cur?.touched} onClick={back}>{t("All case types")}</button>}>
    {guard}{dlg.node}{!cur && <Err e={e} />}{ok && <div className="ok" role="status">{ok}</div>}
    <section className="card">
      {row.rules.length > 0 ? <div className="tbl-fit"><table className="tbl rd-list">
        <thead><tr><th>{t("Name")}</th><th>{t("When")}</th><th>{t("For")}</th><th>{t("Next")}</th><th>{t("Used")}</th><th /></tr></thead>
        <tbody>{row.rules.map((r) => { const s = row.state?.[r.id], on = cur?.was?.id === r.id; return <tr key={r.id} className={on ? "on" : ""}>
          <td>{r.name}{s?.wrong && <div className="small late-t">{say(s.wrong)}</div>}{!!s?.failed && <div className="small late-t">{t("Could not be opened")}: {s.failed}</div>}</td>
          <td>{whenWords(r.when)}{r.until && <div className="small muted">{t("Until the day")} {dayWords(r.until)}</div>}</td><td>{forWords(r.for, listName)}</td><td className="nw">{nextWords(r, s)}</td>
          <td><Toggle label={t(r.on ? "On" : "Off")} on={r.on} disabled={ro || busy || !!cur?.touched} set={() => turn(r)} /></td>
          <td className="acts"><button type="button" className="link" aria-label={`${t(on ? "Close" : ro ? "Show" : "Edit")} ${r.name}`} disabled={cur?.touched} onClick={() => start(on ? undefined : { now: r, was: r })}>{t(on ? "Close" : ro ? "Show" : "Edit")}</button></td>
        </tr>; })}</tbody>
      </table></div> : !cur && <Empty>{t("No rule yet")}</Empty>}
      {open.map((s) => <p key={s.node}>{t("No rule yet for the start “{start}”").replace("{start}", () => s.name || s.node)}<span className="small muted">, {s.when ? whenWords(s.when) : s.text}</span>
        {!ro && !cur && <> <button type="button" className="link" onClick={() => start(fresh(newClock(s, s.name)))}>{t("New rule")}</button></>}</p>)}
      {cur && <Edit key={cur.was?.id ?? "new"} row={row} lists={lists ?? []} r={cur.now} ro={ro} e={e} busy={busy} tests={has(me, "cm:designer")} touched={!!cur.touched}
        set={(x) => { setE(undefined); setCur((d) => d && { ...d, touched: true, now: { ...d.now, ...x } }); }} onCancel={() => start()} onDrop={cur.was && (() => drop(cur.was!))}
        onSave={() => put(withRule(row.rules, cur.was, cur.now), t("Saved"))} />}
      {!ro && !cur && <div className="bar"><button type="button" className="btn-s" onClick={() => start(fresh(newClock()))}>{t("New rule")}</button></div>}
    </section>
    {row.by && <p className="small muted mt">{t("Last changed by")} {row.by}{row.updatedAt && `, ${dt(row.updatedAt)}`}</p>}
  </Page>;
}

/** What may stand in a text and is filled in when a case is opened. */
const WORDS: [string, string][] = [["unit", "Name of the unit"], ["row", "Name of the row"], ["date", "Date"], ["month", "Month"], ["year", "Year"], ["budgetYear", "Fiscal year"]];
const Insert = ({ add }: { add: (x: string) => void }) =>
  <Dropdown a={{ "aria-label": t("Insert into the text") }} placeholder={t("Insert into the text")} value="" options={WORDS.map(([k, l]) => ({ value: `{${k}}`, label: t(l) }))} onChange={(x: string) => x && add(x)} />;

const FITS = ["text", "textarea", "select", "radio", "enum", "number", "money", "checkbox", "boolean", "org"];
const isYes = (f?: AskedField) => f?.type === "checkbox" || f?.type === "boolean", isNo = (f?: AskedField) => f?.type === "number" || f?.type === "money";

/** One first answer, asked as its form asks it. */
function Answer({ f, name, v, around, orgs, ro, set }: { f?: AskedField; name: string; v: unknown; around?: Record<string, unknown>; orgs: { value: string; label: string }[]; ro?: boolean; set: (v: unknown) => void }) {
  const a = { "aria-label": name };
  if (f?.from) return <ListChoice f={{ ...f, type: "select" } as FormField} v={v} ro={ro} a={a} around={around} set={(x) => set(x ?? "")} />;
  if (isYes(f)) return <Dropdown required disabled={ro} a={a} value={String(v ?? "")} options={[{ value: "true", label: t("Yes") }, { value: "false", label: t("No") }]} onChange={(x: string) => set(x === "true")} />;
  if (f?.type === "org" || f?.options?.length) return <Dropdown disabled={ro} a={a} value={String(v ?? "")} options={f!.type === "org" ? orgs : f!.options!} onChange={(x: string) => set(x ?? "")} />;
  return <input {...a} disabled={ro} type={isNo(f) ? "number" : "text"} step="any" value={String(v ?? "")} onChange={(x) => set(isNo(f) && x.target.value !== "" ? Number(x.target.value) : x.target.value)} />;
}

function Edit({ row, lists, r, ro, e, busy, tests, touched, set, onSave, onCancel, onDrop }: {
  row: ClockRow; lists: ChoiceList[]; r: ClockRule; ro: boolean; e?: string; busy: boolean; /** may open a test case */ tests: boolean; touched: boolean;
  set: (x: Partial<ClockRule>) => void; onSave: () => void; onCancel: () => void; onDrop?: () => void;
}) {
  usePeople();
  const { data: orgs } = useLoad(orgOptions);
  // the questions of the version cases run on today
  const { data: asked } = useLoad(async () => {
    const v = (await api.get<Version[]>(`/api/processes/${e64(row.process)}/versions`)).find((x) => x.no === row.version?.no);
    return v ? api.get<AskedField[]>(`/api/versions/${v.id}/asked`) : [];
  }, [row.process, row.version?.no]);
  const [tried, setTried] = useState<ClockTried>(), [wrong, setWrong] = useState<string>(), [trying, setTrying] = useState(false);
  useEffect(() => { setTried(undefined); setWrong(undefined); }, [r]); // what was tried is of the rule as it was
  const may = (asked ?? []).filter((f) => f.start && !f.fixed && !f.calc && FITS.includes(f.type)), of = (k: string) => (asked ?? []).find((f) => f.key === k), label = (k: string) => of(k)?.label || k;
  const w = r.when, when = (x: Partial<ClockWhen>) => set({ when: { ...w, ...x } }), units = r.for.units ?? [], list = lists.find((x) => x.key === r.for.list);
  const starts = row.starts ?? [], first = starts.find((s) => !s.timer) ?? starts[0];
  const naming = may.find((f) => f.key === row.titleField), vars = r.vars ?? {};
  const answer = (k: string, v: unknown) => { const n = { ...vars }; if (v === undefined) delete n[k]; else n[k] = v; set({ vars: Object.keys(n).length ? n : undefined }); };
  const rest = Object.keys(vars).filter((k) => k !== naming?.key);
  const days = Array.from({ length: 31 }, (_, i) => ({ value: String(i + 1), label: i === 30 ? t("The last day") : String(i + 1) }));
  const tryIt = async (open?: boolean) => {
    setTrying(true); setWrong(undefined);
    try { setTried(await api.post<ClockTried>(`/api/clock-plans/${e64(row.process)}/try`, { rule: r, ...(open ? { open } : {}) })); } catch (x) { setWrong(said(x)); } finally { setTrying(false); }
  };
  return <fieldset className="rd-ed" disabled={ro} aria-label={r.name || t("New rule")}>
    <div className="row2">
      <Field label={t("Name")}><input autoFocus={!r.name} maxLength={200} value={r.name} onChange={(x) => set({ name: x.target.value })} /></Field>
      {starts.length > 1 && <Field label={t("Begins at")}><Dropdown required disabled={ro} value={r.start || first?.node} options={starts.map((s) => ({ value: s.node, label: s.name || t("Start without a name") }))} onChange={(x: string) => x && set({ start: x })} /></Field>}
      {!!row.apps?.length && <Field label={t("App")}><Dropdown disabled={ro} value={r.app ?? ""} placeholder={t("No app")} options={row.apps.map((x) => ({ value: x.key, label: x.name }))} onChange={(x: string) => set({ app: x || undefined })} /></Field>}
    </div>
    <div className="row2">
      <Field label={t("When")}><Dropdown required disabled={ro} value={w.every} options={[{ value: "once", label: t("Once") }, { value: "week", label: t("Every week") }, { value: "month", label: t("Every month") }, { value: "year", label: t("Every year") }]}
        onChange={(x: ClockWhen["every"]) => x && when({ every: x, month: w.month || 1, day: w.day || 1 })} /></Field>
      {w.every === "once" && <div className="fld"><span className="fld-l">{t("Day")}</span><DateInput label={t("Day")} disabled={ro} value={w.date} onChange={(date) => when({ date })} /></div>}
      {w.every === "week" && <Field label={t("Day")}><Dropdown required disabled={ro} value={String(w.weekday)} options={weekdays()} onChange={(x: string) => x && when({ weekday: Number(x) })} /></Field>}
      {w.every === "year" && <Field label={t("Month")}><Dropdown required disabled={ro} value={String(w.month || 1)} options={months()} onChange={(x: string) => x && when({ month: Number(x) })} /></Field>}
      {(w.every === "month" || w.every === "year") && <Field label={t("Day")}><Dropdown required disabled={ro} value={String(w.day || 1)} options={days} onChange={(x: string) => x && when({ day: Number(x) })} /></Field>}
      <Field label={t("Time")}><input type="time" value={w.at} onChange={(x) => when({ at: x.target.value })} /></Field>
      <Field label={t("On a day off")}><Dropdown required disabled={ro} value={w.shift} options={SHIFTS.map(([value, l]) => ({ value, label: t(l) }))} onChange={(x: ClockWhen["shift"]) => x && when({ shift: x })} /></Field>
      {w.every !== "once" && <div className="fld"><span className="fld-l">{t("Until the day")}</span><DateInput label={t("Until the day")} disabled={ro} value={r.until} onChange={(x) => set({ until: x || undefined })} /></div>}
      <Field label={t("If a time was missed")}><Dropdown required disabled={ro} value={r.late} options={[{ value: "last", label: t("Open the last one") }, { value: "all", label: t("Open every one") }, { value: "none", label: t("Open none") }]} onChange={(x: ClockRule["late"]) => x && set({ late: x })} /></Field>
    </div>
    <div className="row2">
      <Field label={t("For")}><Dropdown required disabled={ro} value={r.for.kind} options={[{ value: "one", label: t("One case") }, { value: "units", label: t("Each of these units") }, { value: "list", label: t("Each row of a list") }]}
        onChange={(x: ClockRule["for"]["kind"]) => x && x !== r.for.kind && set({ for: { kind: x } })} /></Field>
      {r.for.kind === "one" && <Field label={t("Unit of the organisation")}><Dropdown disabled={ro} value={units[0] ?? ""} placeholder={t("None")} options={orgs ?? []} onChange={(x: string) => set({ for: { kind: "one", ...(x ? { units: [x] } : {}) } })} /></Field>}
      {r.for.kind === "units" && <Field label={t("Units")}><Dropdown multiple disabled={ro} value={units} placeholder={t("Choose")} options={orgs ?? []} onChange={(x: string[]) => set({ for: { kind: "units", units: x } })} /></Field>}
      {r.for.kind === "list" && <>
        <Field label={t("List")}><Dropdown required disabled={ro} value={r.for.list ?? ""} placeholder={t("Choose")} options={lists.map((x) => ({ value: x.key, label: x.name }))} onChange={(x: string) => set({ for: { ...r.for, list: x, unitField: undefined } })} /></Field>
        <Field label={t("The answer the row goes into")}><Dropdown required disabled={ro} value={r.for.field ?? ""} placeholder={t("Choose")} fmt={label} options={may.map((f) => ({ value: f.key, label: f.label || f.key }))} onChange={(x: string) => set({ for: { ...r.for, field: x } })} /></Field>
        <Field label={t("Column with the unit")}><Dropdown disabled={ro} value={r.for.unitField ?? ""} placeholder={t("None")} options={(list?.columns ?? []).map((x) => ({ value: x.key, label: x.name }))} onChange={(x: string) => set({ for: { ...r.for, unitField: x || undefined } })} /></Field>
      </>}
    </div>
    {naming ? <div className="fld"><span className="fld-l">{naming.label || naming.key}</span><Answer f={naming} name={naming.label || naming.key} v={vars[naming.key]} around={vars} orgs={orgs ?? []} ro={ro} set={(v) => answer(naming.key, v === "" ? undefined : v)} />
      {!ro && ["text", "textarea"].includes(naming.type) && !naming.from && <Insert add={(x) => answer(naming.key, `${vars[naming.key] ?? ""}${x}`)} />}</div>
      : <div className="fld"><span className="fld-l">{t("Title")}</span><input aria-label={t("Title")} maxLength={300} value={r.title ?? ""} onChange={(x) => set({ title: x.target.value })} />{!ro && <Insert add={(x) => set({ title: `${r.title ?? ""}${x}` })} />}</div>}
    <div className="fld"><span className="fld-l">{t("First answers")}</span>
      {rest.map((k) => <div key={k} className="of-v"><span>{label(k)}</span><Answer f={of(k)} name={label(k)} v={vars[k]} around={vars} orgs={orgs ?? []} ro={ro} set={(v) => answer(k, v)} />
        {!ro && <button type="button" className="pk-x" aria-label={`${t("Remove")} ${label(k)}`} onClick={() => answer(k, undefined)}>×</button>}</div>)}
      {!ro ? <Dropdown a={{ "aria-label": t("Add a value") }} placeholder={t("Add a value")} value="" options={may.filter((f) => f.key !== naming?.key && f.key !== r.for.field && !(f.key in vars)).map((f) => ({ value: f.key, label: f.label || f.key }))}
        onChange={(k: string) => k && answer(k, isYes(of(k)) ? true : of(k)?.options?.[0]?.value ?? "")} /> : !rest.length && <span className="muted">–</span>}</div>
    <Field label={t("Counts as opened by")}><Dropdown disabled={ro} value={r.opener ?? ""} placeholder={t("The system")} options={peopleOptions([r.opener])} onChange={(x: string) => set({ opener: x || undefined })} /></Field>
    <Err e={e ?? wrong} />
    {!ro && <div className="bar"><button type="button" className="btn" disabled={busy || !touched} onClick={onSave}>{t("Save")}</button><button type="button" className="btn-s" onClick={onCancel}>{t("Cancel")}</button>
      <button type="button" className="btn-o" disabled={trying} onClick={() => tryIt()}>{t("Try it")}</button>{onDrop && <button type="button" className="link danger" disabled={busy} onClick={onDrop}>{t("Remove this rule")}</button>}</div>}
    {tried && <Tried x={tried} again={tests && !tried.case ? () => tryIt(true) : undefined} busy={trying} />}
  </fieldset>;
}

function Tried({ x, again, busy }: { x: ClockTried; again?: () => void; busy: boolean }) {
  return <div role="status">
    {x.error && <Err e={say(x.error)} />}
    {x.case && <div className="ok">{t("Test case")} {x.case.id ? <Link href={`/cases/${x.case.id}`}>{x.case.number}</Link> : x.case.number}</div>}
    <dl className="kv"><dt>{t("Next times")}</dt><dd>{x.moments?.length ? x.moments.map((m) => <div key={m}>{dt(m)}</div>) : t("None")}</dd>
      <dt>{t("Number of cases")}</dt><dd>{x.total}</dd>{x.version && <><dt>{t("Version")}</dt><dd>{x.version.no}{x.version.name && `, ${x.version.name}`}</dd></>}</dl>
    {!!x.targets?.length && <div className="tbl-fit"><table className="tbl"><thead><tr><th>{t("For")}</th><th>{t("Title")}</th></tr></thead>
      <tbody>{x.targets.map((y) => <tr key={y.code}><td>{y.name || "–"}{y.nobody && <div className="small late-t">{t("Nobody works in this unit")}</div>}{y.left && <div className="small late-t">{say(y.left)}</div>}</td><td>{y.title}</td></tr>)}</tbody></table></div>}
    {again && <div className="bar"><button type="button" className="btn-s" disabled={busy} onClick={again}>{t("Open one test case")}</button></div>}
  </div>;
}
