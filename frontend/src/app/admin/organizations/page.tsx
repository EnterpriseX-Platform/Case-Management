"use client";
// Organisations people belong to, as a tree: a ministry, its departments,
// their agencies. Referred to by code everywhere. In and out as Excel.
import More from "@/components/More";
import DateInput from "@lowcode/ui/DateInput";
import { t, currentLang } from "@/lib/i18n";
import { useEffect, useState, useMemo } from "react";
import { api, Organization, OrgSettings, UserAttribute } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { useDialog } from "@lowcode/ui/useDialog";
import Dropdown from "@lowcode/ui/Dropdown";
import Nothing from "@/components/Nothing";
import { Err, Field, Page } from "@/components/ui";
import { above, orgPath, parentChoices, treeLines } from "@/lib/orgtree";
import { say } from "@/lib/say";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import FactsEditor, { withKeys } from "@/components/FactsEditor";
import ImportTable from "@/components/ImportTable";
import Modal from "@lowcode/ui/Modal";

const day = (s?: string) => (s ? s.slice(0, 10) : "");
const toIso = (s: string) => (s ? new Date(s + "T00:00:00Z").toISOString() : undefined);
type Edit = Organization & { isNew?: boolean };

export default function Organizations() {
  const { data, error, reload } = useLoad(() => api.get<Organization[]>("/api/organizations"));
  const { data: cfg, reload: reloadCfg } = useLoad(() => api.get<OrgSettings>("/api/organization-settings"));
  const [tab, setTab] = useState<"list" | "import" | "settings">("list");
  const [q, setQ] = useState("");
  const [type, setType] = useState("");
  const [state, setState] = useState("");
  const [closed, setClosed] = useState<Set<string>>(new Set());
  const [edit, setEdit] = useState<Edit>();
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const dlg = useDialog();
  const all = useMemo(() => data ?? [], [data]);
  const facts = cfg?.attributes ?? [];
  const lines = useMemo(() => treeLines(all, closed, q, (o) => (!type || o.type === type) && (!state || o.active === (state === "active"))), [all, closed, q, type, state]);
  const parents = useMemo(() => new Set(all.map((o) => (o.parent ?? "").toUpperCase()).filter(Boolean)), [all]);
  const toggle = (c: string) => { const n = new Set(closed); if (!n.delete(c)) n.add(c); setClosed(n); };
  const remove = async (o: Organization) => {
    if (!(await dlg.confirm(`${t("Delete")} ${o.name} (${o.code})?`, { ok: t("Remove"), danger: true }))) return;
    api.del(`/api/organizations/${encodeURIComponent(o.code)}`).then(() => { setE(undefined); reload(); }).catch((x) => setE(say(x.message)));
  };
  const tabs = [["list", `${t("Organisations")} (${all.length.toLocaleString()})`], ["import", t("Import")], ["settings", t("Types and facts")]] as const;
  return (
    <Page title={t("Organisations")} actions={tab === "list" && <>
      <button className="btn" onClick={() => setEdit({ code: "", name: "", active: true, isNew: true })}>{t("New organisation")}</button><More><button className="btn-o" disabled={!all.length} onClick={() => api.download(`/api/import-targets/orgs/file?lang=${currentLang()}`).catch((x) => setE(say(x.message)))}>{t("Export to Excel")}</button></More></>}>
      {dlg.node}
      <div className="tabs">{tabs.map(([k, l]) => <button key={k} className={tab === k ? "on" : ""} onClick={() => { setTab(k); setMsg(undefined); setE(undefined); }}>{l}</button>)}</div>
      <Err e={e ?? error} />{msg && <div className="ok" role="status">{msg}</div>}
      {tab === "list" && <>
        <div className="filters au-f">
          <input type="search" aria-label={t("Search")} placeholder={t("Name, code or fact")} value={q} onChange={(x) => setQ(x.target.value)} />
          {!!cfg?.types?.length && <Dropdown value={type} placeholder={t("Every type")} onChange={setType} options={[{ value: "", label: t("Every type") }, ...cfg.types.map((x) => ({ value: x, label: x }))]} />}
          <Dropdown value={state} placeholder={t("Active or not")} onChange={setState} options={[{ value: "", label: t("Active or not") }, { value: "active", label: t("Active") }, { value: "inactive", label: t("Not active") }]} />
          {parents.size > 0 && !q && <button className="link" onClick={() => setClosed(closed.size ? new Set() : new Set(parents))}>{closed.size ? t("Open all") : t("Close all")}</button>}
        </div>
        {data && !all.length ? <Nothing title={t("No organisation yet")} actions={<><button type="button" className="btn" onClick={() => setEdit({ code: "", name: "", active: true, isNew: true })}>{t("New organisation")}</button><button type="button" className="btn-s" onClick={() => setTab("import")}>{t("Read from Excel")}</button></>}>{t("The organisations people belong to and cases come from. One may stand under another.")}</Nothing>
          : data && !lines.length ? <Nothing title={t("No organisation fits the search.")} actions={<button type="button" className="btn-o" onClick={() => { setQ(""); setType(""); setState(""); }}>{t("Show all")}</button>} />
          : <div className="tbl-fit"><table className="tbl st og" role="treegrid" aria-label={t("Organisations")}>
            <thead><tr><th>{t("Name")}</th><th>{t("Code")}</th><th>{t("Type")}</th>{facts.slice(0, 3).map((f) => <th key={f.key}>{f.label}</th>)}<th>{t("Effective")}</th><th>{t("Status")}</th><th /></tr></thead>
            <tbody>{lines.slice(0, 1000).map(({ org: o, depth, below, open, hit }) => (
              <tr key={o.code} role="row" aria-level={depth + 1} aria-expanded={below ? open : undefined} className={hit ? "" : "og-up"}>
                <td><div className="og-n" style={{ paddingLeft: Math.min(depth, 8) * 20 }}>
                  {below ? <button className="og-t" aria-label={`${open ? t("Close") : t("Open")} ${o.name}`} onClick={() => toggle(o.code.toUpperCase())}>{open ? "▾" : "▸"}</button> : <span className="og-t" />}
                  <button className="link" onClick={() => setEdit(o)}>{o.name}</button>{!!below && <span className="small muted">{below}</span>}</div></td>
                <td className="mono">{o.code}</td><td className="small">{o.type || "-"}</td>
                {facts.slice(0, 3).map((f) => <td key={f.key} className="small">{o.attrs?.[f.key] || "-"}</td>)}
                <td className="small nw">{o.effectiveFrom || o.effectiveTo ? `${day(o.effectiveFrom) || "…"} – ${day(o.effectiveTo) || "…"}` : "-"}</td>
                <td className="nw"><span className={"st st-" + (o.active ? "active" : "inactive")}>{t(o.active ? "Active" : "Not active")}</span></td>
                <td className="nw"><button className="link" onClick={() => setEdit({ code: "", name: "", active: true, parent: o.code, type: o.type, isNew: true })}>{t("Add below")}</button></td>
              </tr>
            ))}</tbody>
          </table>{lines.length > 1000 && <p className="small muted">{t("The first 1,000 are shown. Search to find the others.")}</p>}</div>}
      </>}
      {tab === "import" && <ImportTable target="orgs" onDone={reload} />}
      {tab === "settings" && cfg && <Settings cfg={cfg} onSaved={() => { setMsg(t("Saved")); setE(undefined); reloadCfg(); }} onError={(m) => setE(say(m))} />}
      {edit && <OrgDialog org={edit} all={all} cfg={cfg ?? {}} onClose={() => setEdit(undefined)} onRemove={() => { const o = all.find((x) => x.code === edit.code); setEdit(undefined); if (o) void remove(o); }} onSaved={() => { setEdit(undefined); setMsg(t("Saved")); setE(undefined); reload(); }} />}
    </Page>
  );
}

function OrgDialog({ org, all, cfg, onClose, onSaved, onRemove }: { org: Edit; all: Organization[]; cfg: OrgSettings; onClose: () => void; onSaved: () => void; onRemove: () => void }) {
  const [o, setO] = useState<Edit>(org);
  const [e, setE] = useState<string>();
  const ch = (p: Partial<Edit>) => setO({ ...o, ...p });
  const save = () => api.put(`/api/organizations/${encodeURIComponent(o.code)}`, o).then(onSaved).catch((x) => setE(say(x.message)));
  const taken = !!o.isNew && all.some((x) => x.code.toUpperCase() === o.code.toUpperCase());
  const top = above(all, org.code);
  return <Modal sheet title={org.isNew ? t("New organisation") : org.name} onClose={onClose} footer={<>
    {!org.isNew && <button type="button" className="link danger og-rm" onClick={onRemove}>{t("Remove")}</button>}<button className="btn-s" onClick={onClose}>{t("Cancel")}</button><button className="btn" disabled={!o.code || !o.name || taken} onClick={save}>{t("Save")}</button></>}>
    <Err e={taken ? t("This code is used already") : e} />
    {!!top.length && <p className="small muted">{orgPath(all, org.code)}</p>}
    <div className="row2">
      <Field label={t("Name")}><input value={o.name} onChange={(x) => ch({ name: x.target.value })} /></Field>
      <Field label={t("Code")}><input className="mono" value={o.code} disabled={!o.isNew} onChange={(x) => ch({ code: x.target.value.trim() })} /></Field>
      <Field label={t("Belongs to")}><Dropdown value={o.parent ?? ""} placeholder={t("Nothing: it stands at the top")} onChange={(v) => ch({ parent: v || undefined })}
        options={[{ value: "", label: t("Nothing: it stands at the top") }, ...parentChoices(all, o.isNew ? "" : o.code).map((x) => ({ value: x.code, label: x.name, hint: orgPath(all, x.code) || x.code }))]} /></Field>
      <Field label={t("Type")}><Dropdown value={o.type ?? ""} placeholder="—" onChange={(v) => ch({ type: v || undefined })} options={[{ value: "", label: "—" }, ...(cfg.types ?? []).map((x) => ({ value: x, label: x }))]} /></Field>
      {(cfg.attributes ?? []).map((f) => <Field key={f.key} label={f.label}>{f.options?.length
        ? <Dropdown value={o.attrs?.[f.key] ?? ""} placeholder="—" onChange={(v) => ch({ attrs: { ...o.attrs, [f.key]: v } })} options={[{ value: "", label: "—" }, ...f.options.map((x) => ({ value: x, label: x }))]} />
        : <input value={o.attrs?.[f.key] ?? ""} onChange={(x) => ch({ attrs: { ...o.attrs, [f.key]: x.target.value } })} />}</Field>)}
      <Field label={t("Effective from")}><DateInput value={day(o.effectiveFrom)} onChange={(v) => ch({ effectiveFrom: toIso(v) })} /></Field>
      <Field label={t("Effective to")}><DateInput value={day(o.effectiveTo)} onChange={(v) => ch({ effectiveTo: toIso(v) })} /></Field>
    </div>
    <label className="ig-ev"><input type="checkbox" checked={o.active} onChange={(x) => ch({ active: x.target.checked })} />{t("Active")}</label>
  </Modal>;
}

function Settings({ cfg, onSaved, onError }: { cfg: OrgSettings; onSaved: () => void; onError: (m: string) => void }) {
  const [types, setTypes] = useState<string[]>(cfg.types ?? []);
  const [facts, setFacts] = useState<UserAttribute[]>(cfg.attributes ?? []);
  useEffect(() => { setTypes(cfg.types ?? []); setFacts(cfg.attributes ?? []); }, [cfg]);
  const now = { types, attributes: withKeys(facts) };
  const dirty = JSON.stringify([types, facts]) !== JSON.stringify([cfg.types ?? [], cfg.attributes ?? []]);
  const unsaved = useUnsaved(dirty);
  return <section className="card">{unsaved}
    <Field label={t("Organisation types")}><Dropdown multiple allowCustom options={types.map((x) => ({ value: x, label: x }))} value={types} onChange={(v: string[]) => setTypes(v)} placeholder={t("Type a name")} /></Field>
    <h3 className="mt">{t("Facts kept about each organisation")}</h3>
    <p className="small muted">{t("For example region, province or central e-mail. They can be filled in, searched, imported and used to group a dashboard.")}</p>
    <FactsEditor rows={facts} set={setFacts} none={t("No facts yet.")} />
    <div className="bar"><button className="btn" disabled={!dirty} onClick={() => api.put("/api/organization-settings", now).then(onSaved).catch((x) => onError(x.message))}>{t("Save")}</button></div>
  </section>;
}
