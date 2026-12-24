"use client";
// The rounds in which case types take new cases. What is saved here counts at
// once; no new version is needed.
import { useEffect, useState } from "react";
import DateTime from "@lowcode/ui/DateTime";
import Dropdown from "@lowcode/ui/Dropdown";
import { Toggle } from "@lowcode/ui/Toggle";
import RoundLine from "@/components/RoundLine";
import { Empty, Err, Field, Page } from "@/components/ui";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { fiscal, t } from "@/lib/i18n";
import { orgOptions } from "@lowcode/core/orgs";
import { peopleOptions, usePeople } from "@lowcode/core/people";
import { newRoundId, repeatRounds, Round, RoundExcept, RoundPlan, RoundState, roundWrong, roundYear } from "@/lib/rounds";
import { said } from "@lowcode/core/said";
import { Text, tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { roleOptions } from "@/lib/rolenames";

type Row = RoundPlan & { processId?: string; name: string; state?: RoundState; mayEdit?: boolean; appRoles?: { key: string; name: Text; app: Text }[]; by?: string; updatedAt?: string };

export default function RoundsPage() {
  const { data, error, reload } = useLoad(() => api.get<Row[]>("/api/round-plans"));
  const [key, setKey] = useState("");
  const [q, setQ] = useState("");
  useEffect(() => { setKey(new URLSearchParams(location.search).get("type") ?? ""); }, []);
  const row = data?.find((x) => x.process === key) ?? (key ? data?.find((x) => x.processId === key) : undefined);
  if (row) return <Plan key={`${row.process}.${row.rev}`} row={row} back={() => setKey("")} saved={reload} />;
  const hit = (data ?? []).filter((x) => !q.trim() || x.name.toLowerCase().includes(q.trim().toLowerCase()));
  return (
    <Page title={t("Rounds for new cases")}>
      <p className="muted">{t("A case type can take new cases only at certain times, for example from November to January. Choose one to set its rounds.")}</p>
      <Err e={error} />
      {(data?.length ?? 0) > 8 && <div className="filters"><input type="search" placeholder={t("Search")} aria-label={t("Search")} value={q} onChange={(x) => setQ(x.target.value)} /></div>}
      {data && <div className="tbl-fit"><table className="tbl rd-list">
        <thead><tr><th>{t("Case type")}</th><th>{t("New cases")}</th><th>{t("Rounds")}</th></tr></thead>
        <tbody>{hit.map((x) => <tr key={x.process}>
          <td><button className="link" onClick={() => setKey(x.process)}>{x.name}</button></td>
          <td>{x.state ? <RoundLine s={x.state} /> : <span className="muted">{t("At any time")}</span>}</td>
          <td className="num">{x.rounds.length || "–"}</td></tr>)}</tbody>
      </table></div>}
      {data && !hit.length && <Empty>{t("Nothing found")}</Empty>}
    </Page>
  );
}

const day = (add: number, h: number, m = 0) => { const d = new Date(); d.setDate(d.getDate() + add); d.setHours(h, m, 0, 0); return d.toISOString(); };
// a day chosen as an end lasts to the end of the office day, unless another time is given
const endOf = (old: string | undefined, v?: string) => { if (!v || old) return v ?? ""; const d = new Date(v); d.setHours(16, 30, 0, 0); return d.toISOString(); };

function Plan({ row, back, saved }: { row: Row; back: () => void; saved: () => void }) {
  const ro = !row.mayEdit;
  const [p, setP] = useState<RoundPlan>({ process: row.process, rev: row.rev, on: row.on, rounds: row.rounds, message: row.message, days: row.days, roles: row.roles });
  const [open, setOpen] = useState("");
  const [dirty, setDirty] = useState(false);
  const [e, setE] = useState<string>();
  const { data: names } = useLoad(() => (ro ? Promise.resolve([]) : api.get<string[]>("/api/role-names").catch(() => [] as string[])));
  const guard = useUnsaved(dirty);
  const set = (x: Partial<RoundPlan>) => { setP((o) => ({ ...o, ...x })); setDirty(true); setE(undefined); };
  const put = (id: string, x: Partial<Round>) => set({ rounds: p.rounds.map((r) => (r.id === id ? { ...r, ...x } : r)) });
  const wrong = p.rounds.map((r) => ({ r, why: roundWrong(r) })).find((x) => x.why);
  const add = () => { const id = newRoundId(); set({ on: true, rounds: [...p.rounds, { id, name: "", from: day(1, 8, 30), to: day(60, 16, 30) }] }); setOpen(id); };
  const again = () => { const more = repeatRounds(p.rounds, newRoundId); set({ rounds: [...p.rounds, ...more] }); setOpen(more[0]?.id ?? ""); };
  const save = () => {
    if (wrong) { setOpen(wrong.r.id); setE(`${wrong.r.name || t("Round")}: ${wrong.why}`); return; }
    api.put(`/api/round-plans/${encodeURIComponent(p.process)}`, p).then(() => { setDirty(false); saved(); }).catch((x) => setE(said(x)));
  };
  const roles = [...(row.appRoles ?? []).map((r) => ({ value: r.key, label: tx(r.name) || r.key, hint: tx(r.app) })), ...roleOptions(names ?? [])];
  const cur = p.rounds.find((r) => r.id === open);
  return (
    <Page title={row.name} actions={<>
      {dirty && <span className="small muted">{t("Not saved yet")}</span>}
      <button className="btn-o" onClick={back} disabled={dirty}>{t("All case types")}</button>
      {!ro && <button className="btn" disabled={!dirty} onClick={save}>{t("Save")}</button>}</>}>
      {guard}<Err e={e} />
      <section className="card">
        <Toggle label={t("Take new cases only in rounds")} on={p.on} disabled={ro} set={(on) => set({ on })} />
        <p className="small muted">{t(p.on ? "Outside the rounds nobody can open a new case: not here, not in an app, not as an online service." : "New cases can be opened at any time.")}</p>
        {p.rounds.length > 0 && <div className="tbl-fit"><table className="tbl rd-list">
          <thead><tr><th>{t("Round")}</th><th>{t("Fiscal year")}</th><th>{t("Opens on")}</th><th>{t("Closes on")}</th><th>{t("Longer time")}</th><th /></tr></thead>
          <tbody>{p.rounds.map((r) => <tr key={r.id} className={open === r.id ? "on" : ""}>
            <td>{r.name || <span className="muted">{t("No name yet")}</span>}{now(r) && <span className="small">, {t("open now")}</span>}</td><td>{roundYear(r)}</td><td>{dt(r.from)}</td><td>{dt(r.to)}</td><td>{r.except?.length || "–"}</td>
            <td className="acts"><button className="link" aria-expanded={open === r.id} onClick={() => setOpen(open === r.id ? "" : r.id)}>{t(open === r.id ? "Close" : ro ? "Show" : "Edit")}</button></td></tr>)}</tbody>
        </table></div>}
        {!p.rounds.length && <Empty>{t("No round yet")}</Empty>}
        {cur && <Edit key={cur.id} r={cur} ro={ro} set={(x) => put(cur.id, x)} drop={() => { set({ rounds: p.rounds.filter((r) => r.id !== cur.id) }); setOpen(""); }} />}
        {!ro && <div className="bar"><button className="btn-s" onClick={add}>{t("Add a round")}</button>
          {p.rounds.length > 0 && <button className="btn-s" onClick={again}>{t("Repeat for next year")}</button>}</div>}
      </section>
      {p.on && <section className="card">
        <Field label={t("What people read while no round is open")} hint={t("For example when the next round starts, or whom to ask.")}>
          <textarea rows={2} maxLength={1000} disabled={ro} value={p.message ?? ""} onChange={(x) => set({ message: x.target.value })} /></Field>
        <div className="fld"><span className="fld-l">{t("Remind before a round closes")}</span>
          <div className="rd-rem"><input inputMode="numeric" disabled={ro} aria-label={t("Days before the end")} value={p.days || ""} placeholder="0" onChange={(x) => set({ days: Math.min(90, Number(x.target.value.replace(/\D/g, ""))) })} />
            <span>{t("days before, these roles:")}</span>
            <Dropdown multiple disabled={ro} options={roles} value={p.roles ?? []} onChange={(v: string[]) => set({ roles: v })} placeholder={t("Nobody")} /></div></div>
      </section>}
      {row.by && <p className="small muted mt">{t("Last changed by")} {row.by}, {dt(row.updatedAt)}</p>}
    </Page>
  );
}

const now = (r: Round) => { const n = Date.now(); return new Date(r.from).getTime() <= n && n < new Date(r.to).getTime(); };

function Edit({ r, ro, set, drop }: { r: Round; ro: boolean; set: (x: Partial<Round>) => void; drop: () => void }) {
  const y = new Date().getFullYear();
  const years = Array.from(new Set([y - 1, y, y + 1, y + 2, y + 3, ...(r.fiscalYear ? [r.fiscalYear] : [])])).sort();
  const why = roundWrong(r);
  usePeople();
  const { data: orgs } = useLoad(orgOptions);
  const ex = r.except ?? [];
  const put = (i: number, x: Partial<RoundExcept>) => set({ except: ex.map((o, j) => (j === i ? { ...o, ...x } : o)) });
  return (
    <fieldset className="rd-ed" disabled={ro} aria-label={r.name || t("Round")}>
      <div className="row2">
        <Field label={t("Name of the round")}><input autoFocus={!r.name} value={r.name} placeholder={`${t("Requests for")} ${fiscal(y + 1)}`} onChange={(x) => set({ name: x.target.value })} /></Field>
        <div className="fld"><span className="fld-l">{t("Fiscal year")} ({t("optional")})</span><Dropdown a={{ "aria-label": t("Fiscal year") }} value={r.fiscalYear ? String(r.fiscalYear) : ""} placeholder={t("Any year")} disabled={ro}
          options={years.map((n) => ({ value: String(n), label: fiscal(n) }))} onChange={(v) => set({ fiscalYear: v ? Number(v) : undefined })} /></div>
        <DateTime label={t("Opens on")} value={r.from} onChange={(v) => set({ from: v ?? "" })} />
        <DateTime label={t("Closes on")} value={r.to} onChange={(v) => set({ to: endOf(r.to, v) })} />
      </div>
      <DateTime label={t("Last moment to send in a case that was opened in time")} value={r.lastSend} empty={t("No limit")} onChange={(v) => set({ lastSend: v ? endOf(r.lastSend, v) : undefined })} />
      <div className="fld"><span className="fld-l">{t("Longer time for some")}</span>
        <div className="rd-ex">{ex.map((x, i) => <div key={i}>
          <Dropdown a={{ "aria-label": t("Who") }} disabled={ro} options={[{ value: "org", label: t("Organisation") }, { value: "user", label: t("Person") }]} value={x.user !== undefined ? "user" : "org"} onChange={(v) => put(i, v === "user" ? { user: "", org: undefined } : { org: "", user: undefined })} />
          {x.user !== undefined ? <Dropdown a={{ "aria-label": t("Person") }} disabled={ro} options={peopleOptions([x.user])} value={x.user} onChange={(v) => put(i, { user: v })} placeholder={t("Choose a person")} />
            : <Dropdown a={{ "aria-label": t("Organisation") }} disabled={ro} options={orgs ?? []} value={x.org} onChange={(v) => put(i, { org: v })} placeholder={t("Choose an organisation")} />}
          <DateTime label={t("Longer until")} value={x.until} onChange={(v) => put(i, { until: endOf(x.until, v) })} />
          {!ro && <div className="acts"><button className="link danger" onClick={() => set({ except: ex.filter((_, j) => j !== i) })}>{t("Remove")}</button></div>}
        </div>)}
          {!ro && <div><button className="link" style={{ justifySelf: "start" }} onClick={() => set({ except: [...ex, { org: "", until: "" }] })}>+ {t("Give a longer time")}</button></div>}
        </div></div>
      {why && r.name && <div className="ferr" role="status">{why}</div>}
      {!ro && <div className="bar"><button className="link danger" onClick={drop}>{t("Remove this round")}</button></div>}
    </fieldset>
  );
}
