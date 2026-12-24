"use client";
// One list: its entries in a table to change in place, how it is made, where
// it is used and what was changed.
import More from "@/components/More";
import { useState } from "react";
import ListEntries from "@/components/ListEntries";
import ListImportBox from "@/components/ListImportBox";
import ListSettings from "@/components/ListSettings";
import Link from "@/components/TLink";
import { Empty, Err, Page } from "@/components/ui";
import { useUnsaved } from "@lowcode/ui/useUnsaved";
import { api } from "@/lib/api";
import { has, useSession } from "@/lib/useSession";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { listError } from "@lowcode/core/listerrors";
import type { ListDef } from "@/lib/listedit";
import { useParams } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";

type Tab = "entries" | "settings" | "uses" | "changes";

export default function ListPage() {
  const key = String(useParams().key), at = `/api/lists/${encodeURIComponent(key)}`;
  const { data: l, error, setData, reload } = useLoad(() => api.get<ListDef>(at), [key]);
  const [tab, setTab] = useState<Tab>("entries"), [bring, setBring] = useState(false), [e, setE] = useState<string>();
  const [dirty, setDirty] = useState<Partial<Record<Tab, boolean>>>({}); // both tabs stay as they are while the other is looked at
  const leave = useUnsaved(Object.values(dirty).some(Boolean));
  if (!l) return <Page title={t("List of choices")} crumb={{ href: "/admin/lists", label: t("Lists of choices") }}><Err e={error} /></Page>;
  const file = (q: string) => { setE(undefined); api.download(`${at}/file?${q}`).catch((x) => setE(listError(x.message))); };
  return (
    <Page title={l.name} crumb={{ href: "/admin/lists", label: t("Lists of choices") }} actions={<>
      {l.mayKeep && <button className="btn-o" onClick={() => { setTab("entries"); setBring(true); }}>{t("Import from a file")}</button>}
      <More><button className="btn-o" onClick={() => file("format=xlsx")}>{t("Export Excel")}</button><button className="btn-o" onClick={() => file("format=csv")}>{t("Export CSV")}</button></More></>}>
      {leave}<Err e={e} />
      {l.note && <p className="muted">{l.note}</p>}
      <div className="tabs">{([["entries", "Entries"], ["settings", "How the list is made"], ["uses", "Where it is used"], ["changes", "What was changed"]] as [Tab, string][]).map(([k, label]) => (
        <button key={k} aria-current={tab === k ? "page" : undefined} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{t(label)}{dirty[k] ? " •" : k === "entries" ? ` (${l.count.toLocaleString()})` : ""}</button>))}</div>
      {bring && tab === "entries" && <ListImportBox l={l} close={() => setBring(false)} done={(n) => { setData(n); }} template={(f) => file(`format=${f}&blank=1`)} />}
      <div hidden={tab !== "entries"}><ListEntries l={l} onList={setData} onDirty={(d) => setDirty((x) => ({ ...x, entries: d }))} bring={() => setBring(true)} /></div>
      <div hidden={tab !== "settings"}><ListSettings key={l.key} l={l} onSaved={setData} reload={reload} onDirty={(d) => setDirty((x) => ({ ...x, settings: d }))} /></div>
      {tab === "uses" && <Uses at={at} />}
      {tab === "changes" && <Changes at={at} rev={l.rev} />}
    </Page>
  );
}

type Use = { kind: string; /** a version: of its case type */ id?: string; /** a version: case type and version */ key: string; versionId?: string; name: string; part?: string };
const KIND: Record<string, string> = { list: "List of choices", form: "Form", version: "Case data" };
function Uses({ at }: { at: string }) {
  const { data, error } = useLoad(() => api.get<Use[]>(`${at}/uses`), [at]);
  const href = (u: Use) => (u.kind === "list" ? `/admin/lists/${u.key}` : u.kind === "form" ? `/designer/forms/${u.key}` : `/studio/${u.id && u.versionId ? `${u.id}/${u.versionId}` : u.key}/data`);
  const builds = has(useSession(), "cm:designer"); // a keeper has no way into the builder
  if (error) return <Err e={error} />;
  if (data && !data.length) return <Empty>{t("No form uses this list yet. In a form, choose a dropdown and take its choices from this list.")}</Empty>;
  return <div className="tbl-fit"><table className="tbl"><thead><tr><th scope="col">{t("Name")}</th><th scope="col">{t("Type")}</th><th scope="col">{t("Field")}</th></tr></thead>
    <tbody>{data?.map((u, i) => <tr key={i}><td>{builds || u.kind === "list" ? <Link className="link" href={href(u)}>{u.name}</Link> : u.name}</td><td>{t(KIND[u.kind] ?? u.kind)}</td><td>{u.kind === "version" ? `${t("Version")} ${u.part}` : u.part}</td></tr>)}</tbody></table></div>;
}

type Audit = { at: string; actor: string; action: string; data?: Record<string, any> };
type Line = { code: string; was?: { label: string }; now?: { label: string } };
const WHAT: Record<string, string> = { "list.save": "How the list is made was changed", "list.entries": "Entries were changed", "list.order": "The order was changed", "list.import": "Entries were imported", "export.list": "The list was exported" };
function Changes({ at, rev }: { at: string; rev: string }) {
  const { data, error } = useLoad(() => api.get<{ changes: Audit[]; people: Record<string, string> }>(`${at}/history`), [at, rev]);
  const more = (a: Audit) => a.action === "list.import" ? [a.data?.file, `${t("new")} ${a.data?.created ?? 0}`, a.data?.updated ? `${t("updated")} ${a.data.updated}` : "", a.data?.refused ? `${t("not accepted")} ${a.data.refused}` : ""].filter(Boolean).join(", ")
    : a.action === "list.entries" ? `${a.data?.changed ?? 0} ${t("entries")}` : "";
  return <><Err e={error} /><div className="tbl-fit"><table className="tbl"><thead><tr><th scope="col">{t("When")}</th><th scope="col">{t("Who")}</th><th scope="col">{t("What was changed")}</th></tr></thead>
    <tbody>{data?.changes?.map((a, i) => <tr key={i}><td className="nw">{dt(a.at)}</td><td>{data.people?.[a.actor] ?? a.actor}</td><td>{t(a.data?.new ? "The list was made" : WHAT[a.action] ?? a.action)} <span className="small muted">{more(a)}</span>
      {a.action === "list.entries" && Array.isArray(a.data?.entries) && <details className="lm-what"><summary className="small">{t("Show them")}</summary><ul>{(a.data!.entries as Line[]).map((x, j) => (
        <li key={j}><span className="mono">{x.code}</span> {!x.was ? <>{t("added")}: {x.now?.label}</> : !x.now ? <>{t("taken out")}: {x.was.label}</> : x.was.label !== x.now.label ? <>{x.was.label} → {x.now.label}</> : <>{t("changed")}: {x.now.label}</>}</li>))}</ul></details>}</td></tr>)}</tbody></table></div></>;
}
