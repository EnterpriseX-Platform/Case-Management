"use client";
// Writes nobody knows the end of, and the apps that use a system.
import { useState } from "react";
import Link from "@/components/TLink";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import type { SourceCall, SourceView } from "@/lib/linked";
import { dt } from "@lowcode/core/format";
import { tx } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import type { Dialog } from "./Connection";

export function OpenCalls({ id, apps, dlg }: { id: string; apps: { value: string; label: string }[]; dlg: Dialog }) {
  const { data, error, reload } = useLoad(async () => (await api.get<SourceCall[] | null>(`/api/source-calls?source=${encodeURIComponent(id)}`)) ?? [], [id]), [e, setE] = useState<string>();
  const settle = async (c: SourceCall, saved: boolean) => {
    const note = await dlg.prompt(t(saved ? "It was saved" : "It was not saved"), t("How this was found out"), "", { ok: t("Save") });
    if (note === null) return;
    setE(undefined); api.post(`/api/source-calls/${encodeURIComponent(c.id)}/settle`, { saved, note }).then(reload).catch((x) => setE(x.message));
  };
  if (!data?.length) return <Err e={error} />;
  return <section className="card"><h2>{t("Writes without a certain end")}</h2><Err e={error ?? e} />
    <div className="cx-wrap"><table className="tbl cx"><thead><tr><th scope="col">{t("When")}</th><th scope="col">{t("Who")}</th><th scope="col">{t("App")}</th><th scope="col">{t("Action")}</th><th scope="col">{t("Reference")}</th><th /></tr></thead>
      <tbody>{data.map((c) => <tr key={c.id}><td className="cx-main nw">{dt(c.at)}</td><td data-l={t("Who")}>{c.name || c.person}</td><td data-l={t("App")}>{apps.find((a) => a.value === c.app)?.label ?? c.app}</td><td data-l={t("Action")}>{c.op}</td><td data-l={t("Reference")} className={"mono" + (c.ref ? "" : " e")}>{c.ref}</td>
        <td className="cl-acts nw"><button type="button" className="btn-s" onClick={() => void settle(c, true)}>{t("It was saved")}</button> <button type="button" className="btn-s" onClick={() => void settle(c, false)}>{t("It was not saved")}</button></td></tr>)}</tbody></table></div>
  </section>;
}

export function UsedBy({ s }: { s: SourceView }) {
  if (!s.used?.length) return null;
  return <section className="card"><h2>{t("Used by")}</h2><div className="cx-wrap"><table className="tbl cx"><thead><tr><th scope="col">{t("App")}</th><th scope="col">{t("Linked tables")}</th><th scope="col">{t("Approved actions")}</th></tr></thead>
    <tbody>{s.used.map((u) => <tr key={u.app}><td className="cx-main"><Link href={`/designer/apps/${u.app}?tab=linked`}>{tx(u.name) || u.app}</Link></td><td data-l={t("Linked tables")}>{u.tables.join(", ")}</td><td className="num" data-l={t("Approved actions")}>{u.approved}</td></tr>)}</tbody></table></div></section>;
}
