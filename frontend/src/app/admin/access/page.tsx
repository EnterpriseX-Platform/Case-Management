"use client";
// Access: pick a role, then say per case type what it can do, which cases
// it sees and which actions it may use. A second tab hides, locks or masks
// single case data fields per role.
import More from "@/components/More";
import { t } from "@/lib/i18n";
import { useEffect, useMemo, useState } from "react";
import { api, CaseModel, ProcessDef, Queue, UserProfile, Version } from "@/lib/api";
import { useLoad } from "@lowcode/core/useLoad";
import { setViewAs } from "@/lib/access";
import Dropdown from "@lowcode/ui/Dropdown";
import RoleNames from "@/components/RoleNames";
import RoleTable from "@/components/RoleTable";
import TakeOut, { RIGHTS_OUT } from "@/components/TakeOut";
import { Err, Page } from "@/components/ui";
import { roleText } from "@/lib/app";
import { roleOptions } from "@/lib/rolenames";

type Rule = { field: string; op: string; value?: string };
type Entry = { target: string; level: string; scope?: Rule[]; any?: boolean; actions?: string[]; allActions?: boolean; ownOrganization?: boolean; andBelow?: boolean; without?: string[] };
type Policy = { role: string; entries: Entry[]; onlyListed?: boolean };
type SysRoles = { rights: { Key: string; Internal: string; Label: string }[]; roles: Record<string, string[]>; envAdmin?: string };
type Field = { key: string; label: string; type: string; hiddenFor?: string[]; readOnlyFor?: string[]; mask?: boolean; unmaskFor?: string[]; logView?: boolean };

const LEVELS = [{ value: "unset", label: "Not set (open)" }, { value: "none", label: "No access" }, { value: "view", label: "View" }, { value: "work", label: "Create and work" }, { value: "manage", label: "Manage" }];
const AREA_LEVELS: Record<string, { value: string; label: string }[]> = {
  operations: [{ value: "none", label: "No access" }, { value: "view", label: "View" }, { value: "manage", label: "Manage" }],
  studio: [{ value: "none", label: "No access" }, { value: "work", label: "Build apps" }, { value: "manage", label: "Build and publish" }],
  dashboards: [{ value: "none", label: "No access" }, { value: "view", label: "View shared with this role" }, { value: "work", label: "Build dashboards" }],
};
const AREAS = [{ key: "operations", label: "Operations" }, { key: "studio", label: "Studio" }, { key: "dashboards", label: "Dashboards" }];
const OPS = [{ value: "eq", label: "is" }, { value: "ne", label: "is not" }, { value: "in", label: "is one of" }, { value: "contains", label: "contains" }];

const scopeKind = (e?: Entry) => {
  const s = e?.scope ?? [];
  if (!s.length) return e?.ownOrganization ? (e.andBelow ? "below" : "org") : "all";
  if (e?.ownOrganization) return "custom";
  if (s.length === 1 && s[0].field === "createdBy" && s[0].value === "$me") return "own";
  if (s.length === 2 && e?.any && s[0].value === "$me" && s[1].value?.startsWith("$user.") && s[1].field === "data." + s[1].value.slice(6)) return "same:" + s[1].value.slice(6);
  return "custom";
};
const scopeFor = (k: string): Pick<Entry, "scope" | "any" | "ownOrganization" | "andBelow"> =>
  k === "own" ? { scope: [{ field: "createdBy", op: "eq", value: "$me" }], any: false, ownOrganization: false, andBelow: false }
    : k.startsWith("same:") ? { scope: [{ field: "createdBy", op: "eq", value: "$me" }, { field: "data." + k.slice(5), op: "eq", value: "$user." + k.slice(5) }], any: true, ownOrganization: false, andBelow: false }
    : { scope: [], any: false, ownOrganization: k === "org" || k === "below", andBelow: k === "below" };

export default function AccessPage() {
  const [tab, setTab] = useState<"roles" | "names" | "fields" | "system" | "table">("roles");
  const { data: sys, reload: reloadSys } = useLoad(() => api.get<SysRoles>("/api/system-roles").catch(() => null as unknown as SysRoles));
  const { data: saved, reload, error } = useLoad(() => api.get<Policy[]>("/api/access"));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: users } = useLoad(() => api.get<UserProfile[]>("/api/users").catch(() => [] as UserProfile[]));
  const { data: queues } = useLoad(() => api.get<Queue[]>("/api/queues").catch(() => [] as Queue[]));
  const [models, setModels] = useState<Record<string, { vid: string; model: CaseModel }>>({});
  useEffect(() => {
    (procs ?? []).forEach((p) => api.get<Version[]>(`/api/processes/${p.key}/versions`).then((vs) => {
      const v = (vs ?? []).find((x) => x.status === "published") ?? vs?.[0];
      if (v) api.get<CaseModel>(`/api/versions/${v.id}/model`).then((m) => setModels((x) => ({ ...x, [p.key]: { vid: v.id, model: m } }))).catch(() => {});
    }).catch(() => {}));
  }, [procs]);
  const [pols, setPols] = useState<Policy[]>([]);
  useEffect(() => { if (saved) setPols(saved); }, [saved]);
  const roles = useMemo(() => Array.from(new Set([
    ...pols.map((p) => p.role), ...(users ?? []).flatMap((u) => u.roles ?? []), ...(queues ?? []).flatMap((q) => q.roles ?? []),
  ].filter((r) => r && !r.startsWith("queue:") && !/^cm:(admin|supervisor|designer|approver|auditor)$/.test(r) || (r && Object.values(sys?.roles ?? {}).flat().includes(r) && !r.startsWith("cm:"))))).sort(), [pols, users, queues, sys]);
  const rightsOf = (r: string) => (sys?.rights ?? []).filter((x) => (sys?.roles[x.Key] ?? []).includes(r)).map((x) => x.Label);
  const [role, setRole] = useState("");
  useEffect(() => { if (!role && roles.length) setRole(roles[0]); }, [roles, role]);
  const [open, setOpen] = useState("");
  const [dirty, setDirty] = useState<Set<string>>(new Set());
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const { data: attrDefs } = useLoad(() => api.get<{ key: string; label: string }[]>("/api/user-attributes").catch(() => [] as { key: string; label: string }[]));
  const attrs = useMemo(() => (attrDefs ?? []).map((a) => a.key), [attrDefs]);
  const attrLabel = (k: string) => attrDefs?.find((a) => a.key === k)?.label ?? k;
  // presets: all, own, and "own or same <attribute>" for every attribute the organisation keeps
  const scopes = [{ value: "all", label: t("All cases") }, { value: "own", label: t("Own cases") }, { value: "org", label: t("Own organisation's cases") }, { value: "below", label: t("Own organisation's cases and those below it") },
    ...(attrDefs ?? []).map((a) => ({ value: "same:" + a.key, label: `${t("Own or same")} ${a.label.toLowerCase()}` })), { value: "custom", label: t("Custom") }];

  const pol = pols.find((p) => p.role === role) ?? { role, entries: [] };
  const entry = (target: string) => pol.entries.find((x) => x.target === target);
  const setEntry = (target: string, p: Partial<Entry>) => {
    const base = entry(target) ?? { target, level: "none" };
    const next = { ...pol, entries: [...pol.entries.filter((x) => x.target !== target), { ...base, ...p }] };
    setPols([...pols.filter((x) => x.role !== role), next]);
    setDirty(new Set(dirty).add(role)); setMsg(undefined);
  };
  const clearEntry = (target: string) => {
    setPols([...pols.filter((x) => x.role !== role), { ...pol, entries: pol.entries.filter((x) => x.target !== target) }]);
    setDirty(new Set(dirty).add(role)); setMsg(undefined);
  };
  const people = (users ?? []).filter((u) => (u.roles ?? []).includes(role)).length;
  const summary = (r: string) => {
    const p = pols.find((x) => x.role === r);
    const rs = rightsOf(r);
    if (rs.includes("Administrator") || rs.includes("Supervisor")) return t("everything");
    const n = (p?.entries ?? []).filter((x) => x.target.startsWith("case:") && x.level !== "none").length;
    return p ? `${n} ${t(n === 1 ? "case type" : "case types")}` : t("not set");
  };
  const publish = async () => {
    setE(undefined);
    try {
      for (const r of dirty) { const p = pols.find((x) => x.role === r); if (p) await api.put(`/api/access/${encodeURIComponent(r)}`, p); }
      setDirty(new Set()); setMsg(t("Access published")); reload();
    } catch (x: any) { setE(x.message); }
  };

  return (
    <Page title={t("Access")} actions={<>
      {msg && <span className="small th-ok">{msg}</span>}
      {tab === "roles" && <button className="btn" disabled={!dirty.size} onClick={publish}>{t("Publish")}</button>}<More>{tab === "roles" && role && <button className="btn-o" onClick={() => setViewAs(role)}>{t("View as role")}</button>}</More>
    </>}>
      <div className="tabs">
        <button className={tab === "roles" ? "on" : ""} onClick={() => setTab("roles")}>{t("Roles")}</button>
        <button className={tab === "names" ? "on" : ""} onClick={() => setTab("names")}>{t("Names of roles")}</button>
        <button className={tab === "fields" ? "on" : ""} onClick={() => setTab("fields")}>{t("Fields")}</button>
        <button className={tab === "system" ? "on" : ""} onClick={() => setTab("system")}>{t("System roles")}</button>
        <button className={tab === "table" ? "on" : ""} onClick={() => setTab("table")}>{t("Side by side")}</button>
      </div>
      <Err e={error ?? e} />
      {tab === "roles" ? (
        <div className="acx">
          <aside className="acx-roles">
            <div className="acx-grp">{t("Roles")}</div>
            {roles.map((r) => <button key={r} className={r === role ? "on" : ""} onClick={() => { setRole(r); setOpen(""); }}><b>{roleText(r)}{dirty.has(r) && <i className="acx-ch" title={t("Changed, not published yet")} />}</b><span>{summary(r)}</span></button>)}
          </aside>
          <div className="acx-main">
            <div className="acx-pick"><Dropdown value={role} onChange={(v) => { setRole(v); setOpen(""); }} options={roleOptions(roles).map((x) => ({ ...x, hint: summary(x.value) }))} a={{ "aria-label": t("Role") }} /></div>
            <div className="acx-title"><b>{roleText(role)}</b><span className="muted small">{people} {t(people === 1 ? "person" : "people")}</span></div>
            <label className="acx-only"><button type="button" className={"check" + (pol.onlyListed ? " on" : "")}
              onClick={() => { setPols([...pols.filter((x) => x.role !== role), { ...pol, onlyListed: !pol.onlyListed }]); setDirty(new Set(dirty).add(role)); setMsg(undefined); }}>{pol.onlyListed ? "✓" : ""}</button>{t("Only the case types set here (others hidden, including new ones)")}</label>
            {rightsOf(role).length > 0 && <div className="small muted acx-rights">{t("System rights")}: {rightsOf(role).map((x) => t(x)).join(", ")}</div>}
            {rightsOf(role).some((x) => x === "Administrator" || x === "Supervisor") ? <div className="muted acx-note">{t("This role has the Administrator or Supervisor right, so it manages every case type and area.")}</div> : <>
              <table className="tbl acx-tbl">
                <thead><tr><th>{t("Case type")}</th><th>{t("Can")}</th><th>{t("Which cases")}</th><th>{t("Actions")}</th></tr></thead>
                <tbody>
                  {(procs ?? []).map((p) => {
                    const tg = "case:" + p.key, en = entry(tg), lvl = en?.level ?? "unset";
                    const acts = [{ key: "create", label: t("Create case") }, ...(models[p.key]?.model.actions ?? []).map((a) => ({ key: a.key, label: a.label }))];
                    const allowedN = en?.allActions ? acts.length : acts.filter((a) => en?.actions?.includes(a.key)).length;
                    const isOpen = open === tg;
                    const fields = models[p.key]?.model.data ?? [];
                    return [
                      <tr key={tg} className={isOpen ? "acx-open" : ""} onClick={() => setOpen(isOpen ? "" : tg)}>
                        <td>{p.name}</td>
                        <td data-l={t("Can")} onClick={(x) => x.stopPropagation()}><Dropdown options={LEVELS.map((l) => ({ ...l, label: t(l.value === "unset" && pol.onlyListed ? "Not set (hidden)" : l.label) }))} value={lvl} onChange={(v) => v === "unset" ? clearEntry(tg) : setEntry(tg, { level: v, ...(v === "none" ? { scope: [], actions: [], allActions: false, without: undefined } : {}), ...(!en && v !== "none" ? { allActions: true } : {}) })} /></td>
                        <td data-l={t("Which cases")} onClick={(x) => x.stopPropagation()}>{lvl === "none" || lvl === "unset" ? <span className="muted">—</span>
                          : <Dropdown options={scopes} value={scopeKind(en)} onChange={(v) => { if (v === "custom") { setOpen(tg); if (scopeKind(en) === "all") setEntry(tg, { scope: [{ field: "createdBy", op: "eq", value: "$me" }] }); } else setEntry(tg, scopeFor(v)); }} />}</td>
                        <td data-l={t("Actions")} className="muted">{lvl === "none" || lvl === "unset" ? "—" : [`${allowedN} ${t("of")} ${acts.length}`, ...RIGHTS_OUT.filter((r) => en?.without?.includes(r.key)).map((r) => t(r.no))].join(", ")}</td>
                      </tr>,
                      isOpen && lvl !== "none" && lvl !== "unset" ? (
                        <tr key={tg + "-e"} className="acx-edit"><td colSpan={4}>
                          <div className="acx-ed">
                            <div>
                              <div className="small muted">{t("Which cases")}</div>
                              <label className="ig-ev"><input type="checkbox" checked={!!en?.ownOrganization} onChange={(x) => setEntry(tg, { ownOrganization: x.target.checked, andBelow: x.target.checked && en?.andBelow })} />{t("Only cases requested by my organisation")}</label>
                              {en?.ownOrganization && <label className="ig-ev"><input type="checkbox" checked={!!en?.andBelow} onChange={(x) => setEntry(tg, { andBelow: x.target.checked })} />{t("Also those of the organisations below it")}</label>}
                              {(en?.scope ?? []).length === 0 && !en?.ownOrganization && <div className="small">{t("All cases of this type")}</div>}
                              {(en?.scope ?? []).map((r, i) => (
                                <div key={i}>
                                  {i > 0 && <button className="fb-join" onClick={() => setEntry(tg, { any: !en?.any })}>{en?.any ? t("or") : t("and")}</button>}
                                  <div className="fb-rule">
                                    <Dropdown options={[{ value: "createdBy", label: t("Created by") }, { value: "stage", label: t("Stage") }, { value: "status", label: t("Status") }, ...fields.map((f) => ({ value: "data." + f.key, label: f.label, hint: t("Case data") }))]}
                                      value={r.field} onChange={(v) => setEntry(tg, { scope: (en?.scope ?? []).map((x, j) => (j === i ? { ...x, field: v } : x)) })} />
                                    <Dropdown options={OPS.map((o) => ({ ...o, label: t(o.label) }))} value={r.op} onChange={(v) => setEntry(tg, { scope: (en?.scope ?? []).map((x, j) => (j === i ? { ...x, op: v } : x)) })} />
                                    <Dropdown allowCustom options={[{ value: "$me", label: t("me") }, ...attrs.map((a) => ({ value: "$user." + a, label: `${t("my")} ${attrLabel(a).toLowerCase()}` }))]} value={r.value}
                                      onChange={(v) => setEntry(tg, { scope: (en?.scope ?? []).map((x, j) => (j === i ? { ...x, value: v } : x)) })} />
                                    <button className="fb-x" aria-label={t("Remove")} onClick={() => setEntry(tg, { scope: (en?.scope ?? []).filter((_, j) => j !== i) })}>×</button>
                                  </div>
                                </div>
                              ))}
                              <button className="link" onClick={() => setEntry(tg, { scope: [...(en?.scope ?? []), attrs[0] ? { field: "data." + attrs[0], op: "eq", value: "$user." + attrs[0] } : { field: "createdBy", op: "eq", value: "$me" }] })}>+ {t("Condition")}</button>
                            </div>
                            <div>
                              <div className="small muted">{t("Actions")}</div>
                              <label className="ig-ev"><input type="checkbox" checked={!!en?.allActions} onChange={(x) => setEntry(tg, { allActions: x.target.checked })} />{t("All actions, including ones added later")}</label>
                              {!en?.allActions && acts.map((a) => (
                                <label key={a.key} className="ig-ev"><input type="checkbox" checked={!!en?.actions?.includes(a.key)}
                                  onChange={(x) => setEntry(tg, { actions: x.target.checked ? [...(en?.actions ?? []), a.key] : (en?.actions ?? []).filter((k) => k !== a.key) })} />{a.label}</label>
                              ))}
                              <div className="small muted mt">{t("Take out of the system")}</div>
                              <TakeOut without={en?.without} onChange={(without) => setEntry(tg, { without })} />
                            </div>
                          </div>
                        </td></tr>
                      ) : null,
                    ];
                  })}
                </tbody>
              </table>
              <table className="tbl acx-tbl mt">
                <thead><tr><th>{t("Area")}</th><th>{t("Can")}</th><th /><th /></tr></thead>
                <tbody>{AREAS.map((a) => (
                  <tr key={a.key}><td>{t(a.label)}</td>
                    <td data-l={t("Can")}><Dropdown options={AREA_LEVELS[a.key].map((l) => ({ ...l, label: t(l.label) }))} value={entry("area:" + a.key)?.level ?? "none"} onChange={(v) => setEntry("area:" + a.key, { level: v })} /></td><td /><td /></tr>
                ))}</tbody>
              </table>
              <div className="small muted mt">{t("A case type nobody has access set for stays open to everyone. Whoever opened a case, worked on it, or can pick up its open task can always read it.")}</div>
            </>}
          </div>
        </div>
      ) : tab === "fields" ? <FieldsTab procs={procs ?? []} models={models} roles={roles} onSaved={(k, m) => setModels((x) => ({ ...x, [k]: { ...x[k], model: m } }))} />
        : tab === "table" ? <RoleTable />
        : tab === "names" ? <RoleNames roles={roles} people={(r) => (users ?? []).filter((u) => u.roles?.includes(r)).length} onSaved={() => setTab("names")} />
        : <SystemTab sys={sys} roles={roles} onSaved={reloadSys} />}
    </Page>
  );
}

function FieldsTab({ procs, models, roles, onSaved }: { procs: ProcessDef[]; models: Record<string, { vid: string; model: CaseModel }>; roles: string[]; onSaved: (k: string, m: CaseModel) => void }) {
  const [pk, setPk] = useState("");
  useEffect(() => { if (!pk && procs.length) setPk(procs[0].key); }, [procs, pk]);
  const cur = models[pk];
  const [rows, setRows] = useState<Field[]>([]);
  useEffect(() => { setRows((cur?.model.data ?? []) as Field[]); }, [cur]);
  const [open, setOpen] = useState("");
  const [msg, setMsg] = useState<string>();
  const [e, setE] = useState<string>();
  const roleOpts = roleOptions(roles);
  const set = (k: string, p: Partial<Field>) => { setRows(rows.map((f) => (f.key === k ? { ...f, ...p } : f))); setMsg(undefined); };
  const save = () => {
    const body: Record<string, Partial<Field>> = {};
    for (const f of rows) body[f.key] = { hiddenFor: f.hiddenFor, readOnlyFor: f.readOnlyFor, mask: f.mask, unmaskFor: f.unmaskFor, logView: f.logView };
    api.put<Version>(`/api/versions/${cur.vid}/field-access`, body).then((v) => { setMsg(t("Saved")); if (v.model) onSaved(pk, v.model as CaseModel); }).catch((x) => setE(x.message));
  };
  const list = (l?: string[]) => (l?.length ? l.map(roleText).join(", ") : <span className="muted">—</span>);
  return (
    <div>
      <div className="acx-bar">
        <Dropdown options={procs.map((p) => ({ value: p.key, label: p.name }))} value={pk} onChange={(v) => { setPk(v); setOpen(""); }} />
        <span className="fb-sp" />{msg && <span className="small th-ok">{msg}</span>}
        <button className="btn" disabled={!cur} onClick={save}>{t("Save")}</button>
      </div>
      <Err e={e} />
      <table className="tbl acx-tbl">
        <thead><tr><th>{t("Field")}</th><th>{t("Hidden from")}</th><th>{t("Read-only for")}</th><th>{t("Sensitive")}</th></tr></thead>
        <tbody>{rows.map((f) => [
          <tr key={f.key} className={open === f.key ? "acx-open" : ""} onClick={() => setOpen(open === f.key ? "" : f.key)}>
            <td>{f.label}<div className="small muted dev-only mono">{f.key}</div></td><td data-l={t("Hidden from")}>{list(f.hiddenFor)}</td><td data-l={t("Read-only for")}>{list(f.readOnlyFor)}</td>
            <td className="small" data-l={t("Sensitive")}>{[f.mask ? t("Masked") : "", f.logView ? t("Views recorded") : ""].filter(Boolean).join(", ") || <span className="muted">—</span>}</td>
          </tr>,
          open === f.key ? (
            <tr key={f.key + "-e"} className="acx-edit"><td colSpan={4}>
              <div className="acx-ed">
                <div>
                  <label className="fb-prop"><span>{t("Hidden from")}</span><Dropdown multiple allowCustom options={roleOpts} value={f.hiddenFor ?? []} onChange={(v: any) => set(f.key, { hiddenFor: v })} /></label>
                  <label className="fb-prop"><span>{t("Read-only for")}</span><Dropdown multiple allowCustom options={roleOpts} value={f.readOnlyFor ?? []} onChange={(v: any) => set(f.key, { readOnlyFor: v })} /></label>
                </div>
                <div>
                  <label className="ig-ev"><input type="checkbox" checked={!!f.mask} onChange={(x) => set(f.key, { mask: x.target.checked })} />{t("Mask the value (show the last 4 characters)")}</label>
                  {f.mask && <label className="fb-prop"><span>{t("Show in full to")}</span><Dropdown multiple allowCustom options={roleOpts} value={f.unmaskFor ?? []} onChange={(v: any) => set(f.key, { unmaskFor: v })} /></label>}
                  <label className="ig-ev"><input type="checkbox" checked={!!f.logView} onChange={(x) => set(f.key, { logView: x.target.checked })} />{t("Record every view in the audit log")}</label>
                </div>
              </div>
            </td></tr>
          ) : null,
        ])}</tbody>
      </table>
      {!rows.length && <div className="muted mt">{t("This case type has no case data fields.")}</div>}
      <div className="small muted mt">{t("Hidden fields are not sent by the server, so they cannot be read in the browser either. Admins and supervisors see every field.")}</div>
    </div>
  );
}

function SystemTab({ sys, roles, onSaved }: { sys: SysRoles | null | undefined; roles: string[]; onSaved: () => void }) {
  const [m, setM] = useState<Record<string, string[]>>({});
  useEffect(() => { if (sys) setM(sys.roles); }, [sys]);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  if (!sys) return null;
  const opts = roleOptions([...roles, ...Object.values(m).flat()]);
  const desc: Record<string, string> = {
    admin: "Users, access, settings, import and every other right",
    supervisor: "Operations, work queues and rules, reassign and fix cases, build dashboards",
    designer: "Build apps: case types, flows, forms and screens",
    approver: "Approve and publish app versions",
    auditor: "Read the audit log and the register of personal data. Sees no cases and changes nothing",
    orgadmin: "Approve registrations and manage the people of their own organisation",
  };
  const save = () => api.put("/api/system-roles", m).then(() => { setMsg(t("Saved")); setE(undefined); onSaved(); }).catch((x) => setE(x.message));
  return (
    <div>
      <Err e={e} />
      <table className="tbl acx-tbl">
        <thead><tr><th>{t("System right")}</th><th>{t("Given by these roles")}</th></tr></thead>
        <tbody>{sys.rights.map((r) => (
          <tr key={r.Key} style={{ cursor: "default" }}>
            <td><b>{t(r.Label)}</b><div className="small muted">{t(desc[r.Key])}</div></td>
            <td data-l={t("Given by these roles")}><Dropdown multiple allowCustom options={opts} value={m[r.Key] ?? []} onChange={(v: any) => { setM({ ...m, [r.Key]: v }); setMsg(undefined); }} placeholder={t("Type a role name")} />
              {r.Key === "admin" && sys.envAdmin && <div className="small muted">{t("Set by whoever runs the server, too")}: {sys.envAdmin}</div>}</td>
          </tr>
        ))}</tbody>
      </table>
      <div className="acx-bar mt"><span className="small muted">{t("One of your own roles has to stay under Administrator, so that you do not lock yourself out.")}</span><span className="fb-sp" />
        {msg && <span className="small th-ok">{msg}</span>}<button className="btn" onClick={save}>{t("Save")}</button></div>
    </div>
  );
}
