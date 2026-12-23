"use client";
// All roles side by side: what each gives by itself. For finding differences
// and gaps; the rights are changed on the other tabs and in the apps.
import { useState } from "react";
import { api } from "@/lib/api";
import { currentLang, t } from "@/lib/i18n";
import { roleText } from "@/lib/app";
import { say } from "@/lib/say";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { REACH } from "./people/PersonAccess";
import { RIGHTS_OUT } from "./TakeOut";
import { Empty, Err } from "./ui";

type Cell = { can: string; reach?: string; opens?: boolean; without?: string[] };
type Row = { kind: "right" | "area" | "app" | "cases" | "queue"; app?: string; name: string; cells: Record<string, Cell> };
type Table = { roles: string[]; people: Record<string, number>; all: string[]; rows: Row[] };

const GROUPS: Record<Row["kind"], string> = { right: "System rights", area: "Areas", app: "Apps", cases: "Cases", queue: "Work queues" };
const CAN: Record<string, string> = { view: "Reads", work: "Works", manage: "Manages", open: "Opens it", yes: "Yes" };
const SHOWN = 8; // roles at first; more are chosen

export default function RoleTable() {
  const { data, error } = useLoad(() => api.get<Table>("/api/role-table"));
  const [picked, setPicked] = useState<string[]>();
  const [q, setQ] = useState("");
  const [diff, setDiff] = useState(false);
  const [e, setE] = useState<string>();
  if (!data) return <Err e={error} />;
  const roles = picked ?? data.roles.slice(0, SHOWN);
  const same = (r: Row) => new Set(roles.map((x) => JSON.stringify(r.cells[x] ?? (data.all.includes(x) ? "all" : "")))).size < 2;
  const rows = data.rows.filter((r) => (!q || `${r.name} ${r.app ?? ""}`.toLowerCase().includes(q.toLowerCase())) && (!diff || !same(r)));
  const cell = (r: Row, role: string) => {
    const c = r.cells[role];
    if (!c) return data.all.includes(role) && r.kind !== "right" && r.kind !== "queue" ? t("Everything there") : <span className="muted">—</span>;
    return <><b>{t(CAN[c.can] ?? c.can)}</b>{c.reach && <div className="small">{t(REACH[c.reach])}</div>}{c.opens && <div className="small">{t("Opens new ones")}</div>}
      {RIGHTS_OUT.filter((x) => c.without?.includes(x.key)).map((x) => <div key={x.key} className="small rgt-no">{t(x.no)}</div>)}</>;
  };
  if (!data.roles.length) return <Empty>{t("There are no roles yet.")}</Empty>;
  return <>
    <Err e={e ?? error} />
    <div className="filters au-f">
      <Dropdown multiple value={roles} onChange={(v: string[]) => setPicked(v)} options={data.roles.map((r) => ({ value: r, label: roleText(r), hint: `${data.people[r] ?? 0} ${t(data.people[r] === 1 ? "person" : "people")}` }))} placeholder={t("Choose roles to compare")} />
      <input type="search" value={q} onChange={(x) => setQ(x.target.value)} placeholder={t("App, case type or queue")} aria-label={t("Search")} />
    </div>
    <div className="pp-bar"><label className="ig-ev"><input type="checkbox" checked={diff} onChange={(x) => setDiff(x.target.checked)} />{t("Only where the roles differ")}</label>
      <span className="small muted">{roles.length} / {data.roles.length} {t("roles shown")}</span><span className="fb-sp" />
      <button className="link" onClick={() => api.download(`/api/role-table/file?lang=${currentLang()}`).catch((x) => setE(say(x.message)))}>{t("Export all roles to Excel")}</button></div>
    {!rows.length ? <Empty>{t("Nothing fits.")}</Empty> : <div className="rgt" tabIndex={0} role="region" aria-label={t("Side by side")}><table className="tbl">
      <thead><tr><th>{t("What")}</th>{roles.map((r) => <th key={r}>{roleText(r)}<div className="small muted">{data.people[r] ?? 0} {t(data.people[r] === 1 ? "person" : "people")}</div></th>)}</tr></thead>
      <tbody>{rows.map((r, i) => [
        rows[i - 1]?.kind !== r.kind && <tr key={r.kind} className="rgt-g"><th colSpan={roles.length + 1} scope="colgroup">{t(GROUPS[r.kind])}</th></tr>,
        <tr key={r.kind + r.app + r.name}><th scope="row">{r.kind === "right" || r.kind === "area" ? t(r.name) : r.name}{r.app && <div className="small muted">{t("in the app")} {r.app}</div>}</th>
          {roles.map((x) => <td key={x} className={diff || same(r) ? "" : "rgt-d"}>{cell(r, x)}</td>)}</tr>])}</tbody>
    </table></div>}
    <p className="small muted">{t("Each role by itself. A person with several roles has what any of them gives. Lines where the roles shown differ are tinted.")}</p>
  </>;
}
