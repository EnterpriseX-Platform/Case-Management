"use client";
// Apps: micro apps put together under one address with their own menu and rights.
import More from "@/components/More";
import Link from "@/components/TLink";
import { useRef, useState } from "react";
import { useRouter } from "@/lib/nav";
import { api, ProcessDef } from "@/lib/api";
import { Text, tx } from "@/lib/app";
import { dt } from "@lowcode/core/format";
import { type IdTable, type Kind, learn } from "@/lib/href";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { has, useSession } from "@/lib/useSession";
import { useDialog } from "@lowcode/ui/useDialog";
import type { Module } from "@/lib/modules";
import Modules from "@/components/Modules";
import NewItem from "@/components/NewItem";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";

/** What an import or a base module made, so that the links to it hold ids at once. */
const learnAll = (ids?: IdTable) => { for (const [kind, m] of Object.entries(ids ?? {})) for (const [key, id] of Object.entries(m ?? {})) learn(kind as Kind, key, id); };

type Row = { key: string; name: Text; status: string; live?: number; waiting?: number; changed?: boolean; parts?: string[]; updatedAt: string; mayDecide?: boolean };

export default function Apps() {
  const s = useSession();
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Row[]>("/api/apps"));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [creating, setCreating] = useState(false);
  const dlg = useDialog();
  const [shelf, setShelf] = useState<Module[]>(); // open while there
  const [busy, setBusy] = useState("");
  const [e, setE] = useState<string>();
  const file = useRef<HTMLInputElement>(null);
  const make = has(s, "cm:designer");
  const create = (key: string, name: string) => api.post<{ key: string; id?: string }>("/api/apps", { key, name }).then((x) => { learn("app", x.key, x.id ?? ""); r.push(`/designer/apps/${x.key}`); }).catch((x) => setE(x.message));
  const load = async (f?: File) => {
    if (!f) return;
    const fd = new FormData();
    fd.append("file", f); fd.append("commit", "1");
    try {
      const j = await api.upload<{ summary?: { app?: string; ids?: IdTable } }>("/api/imports", fd), key = j.summary?.app;
      learnAll(j.summary?.ids);
      if (key) r.push(`/designer/apps/${key}?tab=publish`); else setE(t("The file holds no app; its micro apps were imported as drafts."));
    } catch (x: any) { setE(x.message); }
  };
  const modules = () => { setE(undefined); setCreating(false); api.get<Module[]>("/api/starters").then(setShelf).catch((x) => setE(x.message)); };
  const add = async (m: Module, again = false) => {
    if (m.here || again) {
      const ok = await dlg.confirm(`${t("Bring in once more")}: ${tx(m.title)}?`, { ok: t("Bring in once more"),
        body: t("Case types and the app get a new draft with what the module holds; what you changed in the present draft of the app is lost. Forms, pages, dashboards and reports get a new version, and the earlier ones stay in their lists. Apps in use change only when somebody publishes them.") });
      if (!ok) return;
      again = true;
    }
    setE(undefined); setBusy(m.key);
    try {
      const x = await api.post<{ app?: string; ids?: IdTable }>(`/api/starters/${m.key}`, { again });
      learnAll(x.ids);
      r.push(x.app ? `/designer/apps/${x.app}?tab=publish` : "/studio");
    } catch (x: any) {
      setBusy("");
      if (x.status === 409 && !again) void add(m, true); // parts of it are here, for example a form: only when it is meant
      else setE(x.message);
    }
  };
  const name = (k: string) => procs?.find((p) => p.key === k)?.name ?? k;
  return (
    <Page title={t("Apps")} actions={make && !creating && !shelf && <>
      <input ref={file} type="file" accept=".cmpack,.zip" hidden onChange={(x) => { load(x.target.files?.[0]); x.target.value = ""; }} />
      <button className="btn" onClick={() => setCreating(true)}>{t("New app")}</button>
      <More><button className="btn-s" onClick={modules}>{t("Begin from a base module")}</button><button className="btn-s" onClick={() => file.current?.click()}>{t("From a file")}</button></More></>}>
      <Err e={error ?? e} />
      {creating && <NewItem label={t("New app")} taken={(data ?? []).map((a) => a.key)} onCreate={create} onCancel={() => setCreating(false)} />}
      {shelf && <section className="card" style={{ marginBottom: 16 }}>
        <h2>{t("Begin from a base module")}</h2>
        <p className="muted">{t("The module comes as a draft: look at it, change what you need, say who uses it, then ask for it to be published.")}</p>
        {shelf.length ? <Modules list={shelf} action={(m) => <>
          <button type="button" className="btn-s" disabled={!!busy || !!m.problem} onClick={() => add(m)}>{busy === m.key ? t("Bringing in…") : t(m.here ? "Bring in once more" : "Bring in as a draft")}</button>
          {m.here && <div className="small muted">{t("Here already")}{m.last && <>, {t("Version")} {m.last.version}, {dt(m.last.at)}</>}</div>}</>} /> : <p>{t("This system brings no base modules.")}</p>}
        <div className="bar"><button type="button" className="link" onClick={() => setShelf(undefined)}>{t("Cancel")}</button></div>
      </section>}
      {dlg.node}
      {data?.length ? (
        <div className="tbl-wrap"><table className="tbl">
          <thead><tr><th>{t("App")}</th><th>{t("Micro apps")}</th><th>{t("In use")}</th><th>{t("Updated")}</th></tr></thead>
          <tbody>{data.map((a) => (
            <tr key={a.key}>
              <td><Link href={`/designer/apps/${a.key}${a.waiting && a.mayDecide ? "?tab=publish" : ""}`}>{tx(a.name)}</Link><div className="small muted mono dev-only">{a.key}</div></td>
              <td>{(a.parts ?? []).map(name).join(", ") || "-"}</td>
              <td>{a.live ? `${t("Release")} ${a.live}` : t("Not published yet")}{a.status === "paused" && <>, {t("closed")}</>}
                {a.waiting ? <div className="small">{t("Release")} {a.waiting} {t("waits for approval")}</div> : a.changed ? <div className="small muted">{t("The draft has changes")}</div> : null}</td>
              <td className="small nw">{dt(a.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table></div>
      ) : data && !creating && !shelf && <Nothing title={t("No app yet")} actions={make && <><button type="button" className="btn" onClick={() => setCreating(true)}>{t("New app")}</button><button type="button" className="btn-s" onClick={modules}>{t("Begin from a base module")}</button><button type="button" className="btn-s" onClick={() => file.current?.click()}>{t("From a file")}</button></>}>
        {t("An app puts micro apps together under one address, with its own menu, first page and people.")}</Nothing>}
    </Page>
  );
}
