"use client";
// The names people read for the roles of the organisation. The code stays what
// the sign-in sends and what rules ask for; the name can change at any time.
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { badRoleNames, newRoleKey } from "@/lib/rolekeys";
import { keepRoleNames, type RoleNames as Names } from "@/lib/rolenames";
import { part, type Text } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { Err } from "./ui";

type Row = { key: string; th: string; en: string; /** made here, so its code can still change */ fresh?: boolean };

export default function RoleNames({ roles, people, onSaved }: { roles: string[]; people: (r: string) => number; onSaved: () => void }) {
  const { data, error } = useLoad(() => api.get<Names>("/api/role-titles"));
  const [rows, setRows] = useState<Row[]>([]), [e, setE] = useState<string>(), [msg, setMsg] = useState<string>(), [busy, setBusy] = useState(false);
  const keys = [...new Set([...roles, ...Object.keys(data ?? {})])].sort().join("\n");
  useEffect(() => {
    if (!data) return;
    setRows((old) => [...keys.split("\n").filter(Boolean).map((key) => old.find((x) => x.key === key) ?? { key, th: part(data[key], "th"), en: part(data[key], "en") }), ...old.filter((x) => x.fresh && !keys.split("\n").includes(x.key))]);
  }, [data, keys]);
  const set = (i: number, p: Partial<Row>) => { setRows(rows.map((r, j) => (j === i ? { ...r, ...p } : r))); setMsg(undefined); };
  const bad = badRoleNames(rows), empty = rows.filter((r) => !r.th.trim() && !r.en.trim()).length;
  const add = () => { const key = newRoleKey("", rows.map((r) => r.key)); setRows([...rows, { key, th: "", en: "", fresh: true }]); setMsg(undefined); };
  const save = () => {
    const body: Record<string, Text> = {};
    for (const r of rows) if (r.th.trim() || r.en.trim()) body[r.key.trim()] = r.en.trim() ? { th: r.th.trim(), en: r.en.trim() } : r.th.trim();
    setBusy(true);
    api.put<Names>("/api/role-titles", body).then((x) => { keepRoleNames(x); setRows(rows.map((r) => ({ ...r, fresh: false }))); setE(undefined); setMsg(t("Saved")); onSaved(); }).catch((x) => setE(x.message)).finally(() => setBusy(false));
  };
  return <div>
    <p className="muted rn-say">{t("Write what people read wherever a role is shown or chosen. The code stays as the sign-in sends it, so a name can change at any time without changing a right.")}</p>
    <Err e={error ?? e ?? (bad && t(bad))} />
    <table className="tbl rn">
      <thead><tr><th>{t("Name in Thai")}</th><th>{t("Name in English")}</th><th>{t("Code")}</th><th>{t("People")}</th></tr></thead>
      <tbody>{rows.map((r, i) => <tr key={i}>
        <td data-l={t("Name in Thai")}><input aria-label={`${t("Name in Thai")}: ${r.key}`} value={r.th} maxLength={120} placeholder={r.key} autoFocus={r.fresh && !r.th} onChange={(x) => set(i, { th: x.target.value })} /></td>
        <td data-l={t("Name in English")}><input aria-label={`${t("Name in English")}: ${r.key}`} value={r.en} maxLength={120} onChange={(x) => set(i, { en: x.target.value })} /></td>
        <td data-l={t("Code")}>{r.fresh ? <input aria-label={t("Code")} value={r.key} maxLength={100} onChange={(x) => set(i, { key: x.target.value.replace(/[\s,]/g, "") })} /> : <span className="muted">{r.key}</span>}</td>
        <td data-l={t("People")}>{people(r.key).toLocaleString()}</td></tr>)}</tbody>
    </table>
    <button type="button" className="link" onClick={add}>+ {t("Add a role")}</button>
    <div className="acx-bar mt"><span className="small muted">{empty ? `${empty} ${t(empty === 1 ? "role without a name" : "roles without a name")}` : ""}</span><span className="fb-sp" />
      {msg && <span className="small th-ok" role="status">{msg}</span>}<button className="btn" disabled={busy || !!bad} onClick={save}>{t("Save")}</button></div>
  </div>;
}
