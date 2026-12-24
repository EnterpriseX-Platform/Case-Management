"use client";
// Everybody with an account: found by search and filters, opened one by one,
// changed many at once.
import { useEffect, useState } from "react";
import { api, Organization } from "@/lib/api";
import { date } from "@lowcode/core/format";
import { currentLang, t } from "@/lib/i18n";
import { orgPath } from "@/lib/orgtree";
import { NEEDS, ownRoles, PeopleChoices, PeopleFilter, PeopleList as Page, query, RIGHTS, STATES } from "@/lib/persons";
import { say } from "@/lib/say";
import { useLoad } from "@lowcode/core/useLoad";
import Dropdown from "@lowcode/ui/Dropdown";
import { Empty, Err } from "@/components/ui";
import BulkChange from "./BulkChange";
import PersonPanel from "./PersonPanel";
import { roleOptions } from "@/lib/rolenames";
import { roleText } from "@/lib/app";

const SIZE = 50;
const any = (label: string) => ({ value: "", label: t(label) });

export default function PeopleList({ orgs, choices, onChanged }: { orgs: Organization[]; choices: PeopleChoices; onChanged: () => void }) {
  const [f, setF] = useState<PeopleFilter>({});
  const [typed, setTyped] = useState("");
  const [page, setPage] = useState(1);
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [every, setEvery] = useState(false); // all the filter picks, also on other pages
  const [open, setOpen] = useState<string>(); // by uid: a path says no sign-in name
  const [bulk, setBulk] = useState(false);
  const [msg, setMsg] = useState<string>();
  const [e, setE] = useState<string>();
  const { data, error, reload } = useLoad(() => api.get<Page>(`/api/people?${query(f, page, SIZE)}`), [JSON.stringify(f), page]);
  const none = () => { setSel(new Set()); setEvery(false); };
  const ch = (p: Partial<PeopleFilter>) => { setF((x) => ({ ...x, ...p })); setPage(1); none(); };
  useEffect(() => { const h = setTimeout(() => typed !== (f.q ?? "") && ch({ q: typed }), 300); return () => clearTimeout(h); }, [typed]); // eslint-disable-line react-hooks/exhaustive-deps
  const items = data?.items ?? [], total = data?.total ?? 0, pages = Math.max(1, Math.ceil(total / SIZE));
  const orgName = (c?: string) => orgs.find((o) => o.code === c)?.name ?? c;
  const flip = (id: string) => { const n = new Set(sel); if (!n.delete(id)) n.add(id); setSel(n); setEvery(false); };
  const allHere = items.length > 0 && items.every((u) => sel.has(u.id));
  const filtered = Object.values(f).some(Boolean);
  const count = every ? total : sel.size;
  const sort = (k: string, label: string) => {
    const on = f.sort === k || f.sort === "-" + k || (k === "name" && !f.sort);
    return <th aria-sort={on ? (f.sort?.startsWith("-") ? "descending" : "ascending") : undefined}><button className="pp-sort" onClick={() => ch({ sort: f.sort === k || (k === "name" && !f.sort) ? "-" + k : k })}>{t(label)}{on && (f.sort?.startsWith("-") ? " ↓" : " ↑")}</button></th>;
  };
  const done = (m: string) => { setMsg(m); setE(undefined); reload(); onChanged(); };
  return <>
    <Err e={e ?? error} />{msg && <div className="ok" role="status">{msg}</div>}
    <div className="filters au-f">
      <input type="search" aria-label={t("Search")} placeholder={t("Name, e-mail, phone or position")} value={typed} onChange={(x) => setTyped(x.target.value)} />
      <Dropdown value={f.role ?? ""} placeholder={t("Every role")} onChange={(v) => ch({ role: v })} options={[any("Every role"), { value: "-", label: t("Without a role") }, ...roleOptions(choices.roles)]} />
      {!!orgs.length && <Dropdown value={f.org ?? ""} placeholder={t("Every organisation")} onChange={(v) => ch({ org: v, below: v && v !== "-" ? f.below : undefined })}
        options={[any("Every organisation"), { value: "-", label: t("Without an organisation") }, ...orgs.map((o) => ({ value: o.code, label: o.name, hint: orgPath(orgs, o.code) || o.code }))]} />}
      <Dropdown value={f.state ?? ""} placeholder={t("Active or not")} onChange={(v) => ch({ state: v })} options={[any("Active or not"), ...Object.entries(STATES).map(([value, l]) => ({ value, label: t(l) }))]} />
      <Dropdown value={f.need ?? ""} placeholder={t("Needing a look or not")} onChange={(v) => ch({ need: v })} options={[any("Needing a look or not"), { value: "any", label: t("Everybody who needs a look") }, ...Object.entries(NEEDS).map(([value, l]) => ({ value, label: t(l) }))]} />
    </div>
    <div className="pp-bar">
      {f.org && f.org !== "-" && <label className="ig-ev"><input type="checkbox" checked={!!f.below} onChange={(x) => ch({ below: x.target.checked })} />{t("With the organisations below it")}</label>}
      <span className="small muted" role="status">{total.toLocaleString()} {t(total === 1 ? "person" : "people")}</span>
      {filtered && <button className="link" onClick={() => { setTyped(""); setF({}); setPage(1); none(); }}>{t("Clear filters")}</button>}
      <span className="fb-sp" />
      {count > 0 && <><b className="small">{count.toLocaleString()} {t("selected")}</b><button className="btn-s" onClick={() => setBulk(true)}>{t("Change them")}</button><button className="link" onClick={none}>{t("Select none")}</button></>}
      <button className="link" onClick={() => api.download(`/api/import-targets/users/file?lang=${currentLang()}`).catch((x) => setE(say(x.message)))}>{t("Export to Excel")}</button>
    </div>
    {allHere && total > items.length && <div className="pp-all small">{every ? t("Everybody the filters pick is selected.") : t("Everybody on this page is selected.")} {!every && <button className="link" onClick={() => setEvery(true)}>{t("Select all")} {total.toLocaleString()}</button>}</div>}
    {data && !items.length ? <Empty>{filtered ? t("Nobody fits the filters.") : t("Nobody has an account yet.")}</Empty> : <div className="tbl-fit"><table className="tbl st qu pp">
      <thead><tr><th><input type="checkbox" aria-label={t("Select everybody on this page")} checked={allHere} onChange={() => { setSel(allHere ? new Set() : new Set(items.map((u) => u.id))); setEvery(false); }} /></th>
        {sort("name", "Name")}{!!orgs.length && sort("org", "Organisation")}<th>{t("Roles")}</th><th>{t("Status")}</th>{sort("seen", "Last seen")}<th>{t("Needs a look")}</th></tr></thead>
      <tbody>{items.map((u) => {
        const rights = (u.roles ?? []).filter((r) => RIGHTS[r]).map((r) => t(RIGHTS[r]));
        return <tr key={u.id} className={u.state === "active" ? "" : "pp-off"}>
          <td className="fl-tick"><input type="checkbox" aria-label={u.name || u.id} checked={every || sel.has(u.id)} onChange={() => flip(u.id)} /></td>
          <td><button className="link" onClick={() => setOpen(u.uid ?? u.id)}>{u.name || u.id}</button><div className="small muted">{u.position ? `${u.position}, ` : ""}{u.id}</div></td>
          {!!orgs.length && <td className="small">{orgName(u.organization) || "-"}</td>}
          <td className="small">{[...rights, ...ownRoles(u.roles).map(roleText)].join(", ") || "-"}</td>
          <td className="small nw">{t(STATES[u.state])}{u.until && u.state === "active" && <div className="muted">{t("until")} {date(u.until)}</div>}</td>
          <td className="small nw">{u.lastSeen && !u.lastSeen.startsWith("0001") ? date(u.lastSeen) : t("never")}</td>
          <td className="small">{(u.needs ?? []).map((n) => <div key={n}>{t(NEEDS[n] ?? n)}</div>)}</td>
        </tr>;
      })}</tbody>
    </table></div>}
    {pages > 1 && <div className="pp-pages"><button className="btn-s" disabled={page <= 1} onClick={() => setPage(page - 1)}>{t("Back")}</button><span className="small">{page} / {pages}</span><button className="btn-s" disabled={page >= pages} onClick={() => setPage(page + 1)}>{t("Next")}</button></div>}
    {open && <PersonPanel id={open} orgs={orgs} choices={choices} onClose={() => setOpen(undefined)} onSaved={done} />}
    {bulk && <BulkChange count={count} who={every ? { all: f } : { ids: [...sel] }} orgs={orgs} roles={choices.roles} onClose={() => setBulk(false)} onDone={(n) => { setBulk(false); none(); done(`${t("Changed")}: ${n.toLocaleString()} ${t(n === 1 ? "person" : "people")}`); }} />}
  </>;
}
