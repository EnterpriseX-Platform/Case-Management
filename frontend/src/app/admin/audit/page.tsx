"use client";
// Audit trail: who did what, when, from where. Entries are linked one to the
// next, and the check says whether one was changed or taken out.
import { Fragment, useEffect, useState } from "react";
import { api, Audit, UserProfile } from "@/lib/api";
import { actionName, AUDIT_GROUPS, changes } from "@/lib/audit";
import { dt, fieldValue } from "@lowcode/core/format";
import { keyOf } from "@/lib/href";
import { t } from "@/lib/i18n";
import { useIds } from "@/lib/useIds";
import { useLoad } from "@lowcode/core/useLoad";
import TrafficLog from "@/components/TrafficLog";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import Link from "@/components/TLink";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";
import { personLabel } from "@lowcode/core/people";
import { tx, type Text } from "@lowcode/core/text";

type AuditPage = { items: Audit[]; people: Record<string, string> | null; cases: Record<string, string> | null; before: number; apps?: string[]; appNames?: Record<string, Text> };
type Check = { at: string; sealed: number; problems: { kind: string; no: number; seq: number; at?: string }[] | null; waiting?: number };

const day = (d: string, end = false) => (d ? new Date(`${d}T${end ? "23:59:59" : "00:00:00"}`).toISOString() : "");
const SHOWN = new Set(["data", "before", "sealed", "erased"]);
const PROBLEM: Record<string, string> = { changed: "An entry was changed", missing: "An entry is missing", link: "The end of the trail was cut off", unsealed: "An entry stands outside the chain", backdated: "An entry was put in later with an earlier date", key: "The key of this part is not here" };

export default function AuditPages() {
  const [tab, setTab] = useState("");
  const { data: me } = useLoad(() => api.get<{ roles?: string[] }>("/api/me"));
  useEffect(() => setTab(new URLSearchParams(location.search).get("tab") === "traffic" ? "traffic" : ""), []);
  const go = (k: string) => { setTab(k); history.replaceState(null, "", k ? `?tab=${k}` : location.pathname); };
  const all = me?.roles?.some((r) => r === "cm:admin" || r === "cm:auditor"); // the traffic data belongs to no app
  const tabs = all && <div className="tabs">{[["", "Audit log"], ["traffic", "Computer traffic data"]].map(([k, l]) => <button key={k} className={tab === k ? "on" : ""} onClick={() => go(k)}>{t(l)}</button>)}</div>;
  return tab === "traffic" && all ? <Page title={t("Audit log")}>{tabs}<TrafficLog problems={PROBLEM} /></Page> : <AuditTrail tabs={tabs} />;
}

function AuditTrail({ tabs }: { tabs: React.ReactNode }) {
  useIds(); // the app asked for is told by its name once that is known
  const [f, setF] = useState({ from: "", to: "", actor: "", action: "", ref: "", app: "", denied: "" });
  const [items, setItems] = useState<Audit[]>();
  const [more, setMore] = useState<AuditPage>();
  const [open, setOpen] = useState(-1);
  const [e, setE] = useState<string>();
  const [check, setCheck] = useState<Check | null>();
  const [busy, setBusy] = useState(false);
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => []));
  useEffect(() => { const q = new URLSearchParams(location.search); setF((x) => ({ ...x, app: q.get("app") ?? "", ref: q.get("ref") ?? "" })); api.get<{ last: Check | null }>("/api/audit/check").then((x) => setCheck(x.last)).catch(() => setCheck(undefined)); }, []);
  const qs = (before = 0) => new URLSearchParams(Object.entries({ ...f, from: day(f.from), to: day(f.to, true), before: before ? String(before) : "" }).filter(([, v]) => v)).toString();
  const key = qs();
  const load = (before = 0) => api.get<AuditPage>(`/api/audit?${qs(before)}`).then((p) => {
    setItems((x) => (before ? [...(x ?? []), ...p.items] : p.items)); setE(undefined);
    setMore((m) => ({ ...p, people: { ...(before ? m?.people : {}), ...p.people }, cases: { ...(before ? m?.cases : {}), ...p.cases }, appNames: { ...m?.appNames, ...p.appNames } }));
  }).catch((x) => setE(x.message));
  useEffect(() => { setOpen(-1); const id = setTimeout(() => load(), 250); return () => clearTimeout(id); }, [key]); // eslint-disable-line react-hooks/exhaustive-deps
  const people = more?.people ?? {}, cases = more?.cases ?? {};
  const appName = (k: string) => tx(more?.appNames?.[k]) || t("An app that is gone");
  const what = (a: Audit) => {
    if (a.entity === "case") return <Link href={`/cases/${a.ref}`}>{cases[a.ref] ?? a.ref}</Link>;
    return /^[a-z0-9]{24}$/.test(a.ref ?? "") ? null : <span className="small muted dev-only">{a.ref}</span>;
  };
  const runCheck = async () => { setBusy(true); try { setCheck(await api.post<Check>("/api/audit/check", {})); } catch (x: any) { setE(x.message); } finally { setBusy(false); } };
  const bad = check?.problems ?? [];
  return (
    <Page title={t("Audit log")} actions={<button className="btn-o" onClick={() => api.download(`/api/audit/export?${key}`).catch((x) => setE(x.message))}>{t("Export Excel")}</button>}>
      {tabs}<Err e={e} />
      {check !== undefined && <div className={"au-check" + (bad.length ? " bad" : "")}>
        <b>{!check ? t("Not checked yet") : bad.length ? `${t("The trail does not fit in places")}: ${bad.length}` : t("Complete and unchanged")}</b>
        {check && <span className="small muted">{t("Checked")} {dt(check.at)}, {check.sealed.toLocaleString()} {t("entries")}</span>}
        <button className="link" disabled={busy} onClick={runCheck}>{busy ? t("Checking") : t("Check now")}</button>
        {bad.length > 0 && <ul>{bad.slice(0, 10).map((p, i) => <li key={i}>{t(PROBLEM[p.kind] ?? p.kind)}, {t("entry")} {p.seq || p.no}{p.at ? `, ${dt(p.at)}` : ""}</li>)}</ul>}
      </div>}
      <div className="filters au-f">
        <DateInput label={t("From")} value={f.from} onChange={(v) => setF({ ...f, from: v })} />
        <DateInput label={t("To")} value={f.to} onChange={(v) => setF({ ...f, to: v })} />
        <Dropdown options={[{ value: "", label: t("Everybody") }, ...(users ?? []).map((u) => ({ value: u.uid ?? u.id, label: personLabel(u), hint: u.email }))]} value={f.actor} placeholder={t("Everybody")} allowCustom onChange={(v) => setF({ ...f, actor: v ?? "" })} />
        <Dropdown options={[{ value: "", label: t("Everything") }, ...AUDIT_GROUPS.map(([value, l]) => ({ value, label: t(l) }))]} value={f.action} placeholder={t("Everything")} onChange={(v) => setF({ ...f, action: v })} />
        <input type="search" placeholder={t("Case no. or reference")} aria-label={t("Case no. or reference")} value={f.ref} onChange={(x) => setF({ ...f, ref: x.target.value })} />
        <button type="button" className={"chip-b" + (f.denied ? " on" : "")} aria-pressed={!!f.denied} onClick={() => setF({ ...f, denied: f.denied ? "" : "1" })}>{t("Refused only")}</button>
        {f.app && <button type="button" className="chip-b on" onClick={() => setF({ ...f, app: "" })}>{more ? appName(keyOf("app", f.app)) : t("App")} ×</button>}
      </div>
      {items && !items.length ? <Nothing title={t("Nothing found")}>{t("Choose a longer time or fewer conditions.")}</Nothing> : <div className="tbl-fit"><table className="tbl st">
        <thead><tr><th>{t("Time")}</th><th>{t("Person")}</th><th>{t("What was done")}</th><th>{t("About")}</th><th>{t("IP address")}</th><th /></tr></thead>
        <tbody>{(items ?? []).map((a, i) => {
          const rest = Object.entries(a.data ?? {}).filter(([k, v]) => !SHOWN.has(k) && v !== null && v !== "" && v !== undefined), ch = changes(a.data);
          const has = rest.length + ch.length > 0 || !!a.data?.sealed;
          return <Fragment key={a.seq ?? i}>
            <tr className={a.denied ? "au-no" : ""}><td className="nw">{dt(a.at)}</td><td>{people[a.actor] || (a.actor === "system" || !a.actor ? t("The system") : a.actor)}</td><td>{actionName(a.action)}{a.app && <div className="small muted">{t("App")} {appName(a.app)}</div>}</td><td>{what(a)}</td><td className="mono small">{a.ip || "-"}</td>
              <td className="r">{has && <button className="link" aria-expanded={open === i} onClick={() => setOpen(open === i ? -1 : i)}>{open === i ? t("Close") : t("Details")}</button>}</td></tr>
            {open === i && <tr className="au-d"><td colSpan={6}><AuditDetail a={a} rest={rest} /></td></tr>}
          </Fragment>;
        })}</tbody>
      </table></div>}
      {!!more?.before && <div className="bar mt"><button className="btn-o" onClick={() => load(more.before)}>{t("Show more")}</button></div>}
    </Page>
  );
}

function AuditDetail({ a, rest }: { a: Audit; rest: [string, unknown][] }) {
  const ch = changes(a.data);
  const show = (v: unknown) => (v && typeof v === "object" && !Array.isArray(v) ? JSON.stringify(v) : fieldValue(v));
  return <div className="au-dt">
    {ch.length > 0 && <table><thead><tr><th>{t("Field")}</th><th>{t("Before")}</th><th>{t("After")}</th></tr></thead>
      <tbody>{ch.map((c) => <tr key={c.key}><td>{c.key}</td><td className="muted">{c.was ? show(c.from) : "-"}</td><td>{show(c.to)}</td></tr>)}</tbody></table>}
    {!!a.data?.sealed && <p className="small muted">{t("Personal values are closed here. Those who may see them find them in the timeline of the case.")}</p>}
    {rest.length > 0 && <dl className="kv">{rest.map(([k, v]) => <span key={k} style={{ display: "contents" }}><dt>{k}</dt><dd>{show(v)}</dd></span>)}</dl>}
  </div>;
}
