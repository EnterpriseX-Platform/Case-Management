"use client";
// Apps: micro apps put together under one address with their own menu and rights.
import Link from "@/components/TLink";
import { useRef, useState } from "react";
import { useRouter } from "@/lib/nav";
import { api, ProcessDef } from "@/lib/api";
import { Text, tx } from "@/lib/app";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { has, useSession } from "@/lib/useSession";
import NewItem from "@/components/NewItem";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";

type Row = { key: string; name: Text; status: string; live?: number; waiting?: number; changed?: boolean; parts?: string[]; updatedAt: string; mayDecide?: boolean };

export default function Apps() {
  const s = useSession();
  const r = useRouter();
  const { data, error } = useLoad(() => api.get<Row[]>("/api/apps"));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const [creating, setCreating] = useState(false);
  const [e, setE] = useState<string>();
  const file = useRef<HTMLInputElement>(null);
  const make = has(s, "cm:designer");
  const create = (key: string, name: string) => api.post("/api/apps", { key, name }).then(() => r.push(`/designer/apps/${key}`)).catch((x) => setE(x.message));
  const load = async (f?: File) => {
    if (!f) return;
    const fd = new FormData();
    fd.append("file", f); fd.append("commit", "1");
    try {
      const j = await api.upload<{ summary?: Record<string, unknown> }>("/api/imports", fd);
      const key = j.summary?.app as string | undefined;
      if (key) r.push(`/designer/apps/${key}?tab=publish`); else setE(t("The file holds no app; its micro apps were imported as drafts."));
    } catch (x: any) { setE(x.message); }
  };
  const name = (k: string) => procs?.find((p) => p.key === k)?.name ?? k;
  return (
    <Page title={t("Apps")} actions={make && !creating && <>
      <button className="btn-s" onClick={() => file.current?.click()}>{t("From a file")}</button>
      <input ref={file} type="file" accept=".cmpack,.zip" hidden onChange={(x) => { load(x.target.files?.[0]); x.target.value = ""; }} />
      <button className="btn" onClick={() => setCreating(true)}>{t("New app")}</button></>}>
      <Err e={error ?? e} />
      {creating && <NewItem label={t("New app")} keyLabel={t("Address: /a/…")} onCreate={create} onCancel={() => setCreating(false)} />}
      {data?.length ? (
        <div className="tbl-wrap"><table className="tbl">
          <thead><tr><th>{t("App")}</th><th>{t("Micro apps")}</th><th>{t("In use")}</th><th>{t("Updated")}</th></tr></thead>
          <tbody>{data.map((a) => (
            <tr key={a.key}>
              <td><Link href={`/designer/apps/${a.key}${a.waiting && a.mayDecide ? "?tab=publish" : ""}`}>{tx(a.name)}</Link><div className="small muted">/a/{a.key}</div></td>
              <td>{(a.parts ?? []).map(name).join(", ") || "-"}</td>
              <td>{a.live ? `${t("Release")} ${a.live}` : t("Not published yet")}{a.status === "paused" && <>, {t("closed")}</>}
                {a.waiting ? <div className="small">{t("Release")} {a.waiting} {t("waits for approval")}</div> : a.changed ? <div className="small muted">{t("The draft has changes")}</div> : null}</td>
              <td className="small nw">{dt(a.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table></div>
      ) : data && !creating && <Nothing title={t("No app yet")} actions={make && <><button type="button" className="btn" onClick={() => setCreating(true)}>{t("New app")}</button><button type="button" className="btn-s" onClick={() => file.current?.click()}>{t("From a file")}</button></>}>
        {t("An app puts micro apps together under one address, with its own menu, first page and people.")}</Nothing>}
    </Page>
  );
}
