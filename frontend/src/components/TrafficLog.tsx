"use client";
// Computer traffic data: who used the service, from which address, when.
import { useEffect, useState } from "react";
import { api, UserProfile } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import DateInput from "@lowcode/ui/DateInput";
import Dropdown from "@lowcode/ui/Dropdown";
import { Empty, Err } from "./ui";
import { personLabel } from "@lowcode/core/people";

type Use = { at: string; last: string; n: number; user?: string; ip: string; m: string; p: string; s: number; app?: string; ua?: string };
type Found = { items: Use[]; people: Record<string, string> | null; more: boolean; days: number; since?: string };
type Check = { at: string; batches: number; problems: { kind: string; no: number; at?: string }[] };

const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
const clock = (x: string) => new Date(x).toLocaleTimeString("th-TH", { hour: "2-digit", minute: "2-digit", second: "2-digit" });

export default function TrafficLog({ problems }: { problems: Record<string, string> }) {
  const [f, setF] = useState(() => ({ from: iso(new Date()), to: iso(new Date()), actor: "", ip: "" }));
  const [e, setE] = useState<string>();
  const [check, setCheck] = useState<Check>();
  const [busy, setBusy] = useState(false);
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => []));
  const [data, setData] = useState<Found>();
  const [shown, setShown] = useState(100);
  const qs = f.from && f.to ? new URLSearchParams(Object.entries({ from: new Date(`${f.from}T00:00:00`).toISOString(), to: new Date(+new Date(`${f.to}T00:00:00`) + 864e5).toISOString(), actor: f.actor, ip: f.ip.trim() }).filter(([, v]) => v)).toString() : "";
  useEffect(() => {
    if (!qs) return;
    let old = false;
    const id = setTimeout(() => api.get<Found>(`/api/traffic?${qs}`).then((x) => { if (!old) { setData(x); setShown(100); setE(undefined); } }).catch((x) => { if (!old) setE(x.message); }), 300);
    return () => { old = true; clearTimeout(id); };
  }, [qs]);
  const run = () => { setBusy(true); api.post<Check>("/api/traffic/check", {}).then(setCheck).catch((x) => setE(x.message)).finally(() => setBusy(false)); };
  const bad = check?.problems ?? [];
  return <>
    <Err e={e} />
    <div className={"au-check" + (!check ? " idle" : bad.length ? " bad" : "")}>
      <b>{!check ? t("Who used the service, from which address and when") : bad.length ? `${t("The log does not fit in places")}: ${bad.length}` : t("Complete and unchanged")}</b>
      <span className="small muted">{check ? `${t("Checked")} ${dt(check.at)}` : data ? `${t("Kept for")} ${data.days} ${t("days")}${data.since ? `, ${t("since")} ${dt(data.since)}` : ""}` : ""}</span>
      <button className="link" disabled={busy} onClick={run}>{busy ? t("Checking") : t("Check now")}</button>
      <button className="link" disabled={!qs} onClick={() => api.download(`/api/traffic/export?${qs}`).catch((x) => setE(x.message))}>{t("Export Excel")}</button>
      {bad.length > 0 && <ul>{bad.slice(0, 10).map((p, i) => <li key={i}>{t(problems[p.kind] ?? p.kind)}, {p.no}{p.at ? `, ${dt(p.at)}` : ""}</li>)}</ul>}
    </div>
    <div className="filters au-f">
      <DateInput label={t("From")} value={f.from} onChange={(v) => setF({ ...f, from: v })} />
      <DateInput label={t("To")} value={f.to} onChange={(v) => setF({ ...f, to: v })} />
      <Dropdown options={[{ value: "", label: t("Everybody") }, ...(users ?? []).map((u) => ({ value: u.uid ?? u.id, label: personLabel(u), hint: u.email }))]} value={f.actor} placeholder={t("Everybody")} allowCustom onChange={(v) => setF({ ...f, actor: v ?? "" })} />
      <input type="search" placeholder={t("IP address")} aria-label={t("IP address")} value={f.ip} onChange={(x) => setF({ ...f, ip: x.target.value })} />
    </div>
    {data && !data.items.length ? <Empty>{t("Nothing found")}</Empty> : data && <div className="tbl-fit"><table className="tbl st tr-log">
      <thead><tr><th>{t("Time")}</th><th>{t("Person")}</th><th>{t("IP address")}</th><th>{t("Address opened")}</th><th className="r">{t("Times")}</th><th>{t("Browser or program")}</th></tr></thead>
      <tbody>{data.items.slice(0, shown).map((u, i) => <tr key={i}><td className="nw">{dt(u.at)}{u.n > 1 && u.last !== u.at && <span className="small muted"> – {clock(u.last)}</span>}</td>
        <td>{u.user ? data.people?.[u.user] || u.user : <span className="muted">{t("Nobody signed in")}</span>}</td><td className="mono small">{u.ip}</td>
        <td className="mono small brk">{u.m} {u.p}{u.s >= 400 && <span className="tag"> {u.s}</span>}</td><td className="r">{u.n}<span className="tr-n"> {t("times")}</span></td><td className="small muted tr-ua" title={u.ua}>{u.ua}</td></tr>)}</tbody></table></div>}
    {data && data.items.length > shown && <button className="btn-o" onClick={() => setShown(shown + 100)}>{t("Show more")}</button>}
    {data?.more && data.items.length <= shown && <p className="muted">{t("Only the newest are listed: choose a shorter time, or export.")}</p>}
  </>;
}
