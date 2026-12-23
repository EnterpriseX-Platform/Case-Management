"use client";
// People of the public with an account on the site of an app. They are kept
// apart from the people of the organisation; here an account can be closed.
import { useState } from "react";
import Nothing from "@/components/Nothing";
import { Err, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { tx } from "@/lib/app";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import { date } from "@lowcode/core/format";
import type { Text } from "@lowcode/core/text";
import { useLoad } from "@lowcode/core/useLoad";
import { useDialog } from "@lowcode/ui/useDialog";

type Visitor = { id: string; name: string; email: string; active: boolean; /** the site it was made on */ app: string; at: string };

export default function Visitors() {
  const { data, error, reload } = useLoad(() => api.get<Visitor[] | null>("/api/site-accounts").then((x) => x ?? []));
  const { data: apps } = useLoad(() => api.get<{ key: string; name: Text }[] | null>("/api/apps").catch(() => null));
  const [q, setQ] = useState(""), [e, setE] = useState<string>(), [msg, setMsg] = useState<string>(), dlg = useDialog();
  const word = q.trim().toLowerCase(), shown = (data ?? []).filter((v) => !word || `${v.name} ${v.email}`.toLowerCase().includes(word));
  const change = async (v: Visitor) => {
    if (v.active && !(await dlg.confirm(`${t("Close this account?")} ${v.name}. ${t("The person cannot sign in any more. Their requests stay and go on, and the code of a request still opens it.")}`, { ok: t("Close the account"), danger: true }))) return;
    api.put(`/api/site-accounts/${encodeURIComponent(v.id)}`, { active: !v.active }).then(() => { setE(undefined); setMsg(`${v.name}: ${t(v.active ? "The account is closed" : "The account is open again")}`); reload(); }).catch((x) => { setMsg(undefined); setE(say(x.message)); });
  };
  return <Page title={t("Accounts for visitors")}>{dlg.node}
    <Err e={e ?? error} />{msg && <div className="ok" role="status">{msg}</div>}
    {data && !data.length ? <Nothing title={t("Nobody of the public has an account yet")}>{t("People who make an account on the site of an app stand here. Whether a site has accounts is chosen in the app, under Public site.")}</Nothing> : data && <>
      {data.length > 10 && <div className="filters"><input type="search" placeholder={t("Name or e-mail")} aria-label={t("Name or e-mail")} value={q} onChange={(x) => setQ(x.target.value)} /></div>}
      <table className="tbl st"><thead><tr><th>{t("Name")}</th><th>{t("Made on the site of")}</th><th>{t("Account since")}</th><th>{t("Status")}</th><th /></tr></thead>
        <tbody>{shown.map((v) => <tr key={v.id}><td>{v.name}<div className="small muted">{v.email}</div></td><td>{tx(apps?.find((a) => a.key === v.app)?.name) || t("An app that is gone")}</td><td className="nw">{date(v.at)}</td>
          <td><span className={"tag" + (v.active ? " green" : "")}>{t(v.active ? "Active" : "Closed")}</span></td><td className="nw"><button type="button" className={"btn-s" + (v.active ? " danger" : "")} onClick={() => void change(v)} aria-label={`${t(v.active ? "Close the account" : "Open the account again")}: ${v.name}`}>{t(v.active ? "Close the account" : "Open the account again")}</button></td></tr>)}</tbody></table>
      {!shown.length && <p className="muted">{t("Nobody has this name or address.")}</p>}</>}
  </Page>;
}
