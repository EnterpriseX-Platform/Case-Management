"use client";
import { useRef, useState } from "react";
import { api } from "@/lib/api";
import { changes, checkText, Release } from "@/lib/appdraft";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/nav";
import { useLoad } from "@lowcode/core/useLoad";
import { useSession } from "@/lib/useSession";
import { useDialog } from "@lowcode/ui/useDialog";
import Icon from "@lowcode/ui/Icon";
import { Err, Field } from "@/components/ui";
import { LinkedApprovals, type Sends } from "./LinkedApprovals";
import type { Shared } from "./page";

const STATE: Record<string, string> = { requested: "waits for approval", live: "in use", replaced: "was in use", refused: "refused" };

export function PublishTab({ d, c, users, nameOf, open, flush, reload }: Shared & { open: (tab: string) => void; flush: () => Promise<void>; reload: () => void }) {
  const s = useSession();
  const r = useRouter();
  const dlg = useDialog();
  const [note, setNote] = useState("");
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const who = (id?: string) => users.find((u) => u.id === id)?.name || id || "";
  const errors = d.checks.filter((x) => x.level === "error"), warnings = d.checks.filter((x) => x.level !== "error");
  const waiting = d.releases.find((x) => x.status === "requested"), now = d.releases.find((x) => x.status === "live");
  const { data: asked } = useLoad(() => (waiting ? api.get<Release>(`/api/apps/${d.key}/releases/${waiting.no}`) : Promise.resolve(undefined)), [waiting?.no]);
  const diff = changes(d.liveNow, waiting && asked ? asked.content : c, nameOf);
  const act = async (f: () => Promise<unknown>, done?: string) => { try { await flush(); await f(); setE(undefined); setMsg(done); reload(); } catch (x: any) { setE(x.message); } };
  const first = useRef<Sends>(null); // the ticked actions go before the release; when one fails, the release is not sent
  const own = waiting?.requestedBy === s?.id;
  const refuse = async () => { const x = await dlg.prompt(t("Send the release back"), t("What has to change?"), "", { ok: t("Send back") }); if (x) act(() => api.post(`/api/apps/${d.key}/releases/${waiting!.no}/refuse`, { reason: x })); };
  const back = async (no: number) => { const x = await dlg.prompt(`${t("Go back to release")} ${no}`, t("Why? New cases run on it at once; cases already open stay as they are."), "", { ok: t("Go back") }); if (x) act(() => api.post(`/api/apps/${d.key}/releases/${no}/back`, { reason: x }), `${t("Release")} ${no} ${t("is in use")}`); };
  const outside = Object.entries(d.outside ?? {});
  return (<>
    <Err e={e} />
    {msg && <div className="ok" role="status">{msg}</div>}
    <section className={"card pb-s" + (waiting ? " pb-w" : d.live ? " pb-on" : "")}><Icon name={waiting ? "clock" : d.live ? "check" : "box"} size={24} /><div>
      <h3>{waiting ? `${t("Release")} ${waiting.no} ${t("waits for approval")}` : d.status === "paused" ? t("The app is closed") : d.live ? `${t("People use release")} ${d.live}` : t("Nobody can use this app yet")}</h3>
      <p>{waiting ? <>{who(waiting.requestedBy)} {t("asked for it on")} {dt(waiting.requestedAt)}{waiting.note && <q>{waiting.note}</q>}</>
        : now?.decidedAt ? <>{t("Approved by")} {who(now.decidedBy)}, {dt(now.decidedAt)}</> : errors.length ? t("Put the points below right, then send it for approval.") : t("Send it for approval. Once approved, the people you chose can open it.")}</p></div></section>
    {(errors.length > 0 || warnings.length > 0) && !waiting && <section className="card">
      <h3>{errors.length ? `${t("To put right before publishing")} (${errors.length})` : t("Worth a look")}</h3>
      <ul className="ap-checks">{[...errors, ...warnings].map((x, i) => (
        <li key={i} className={x.level}><span>{checkText(x)}</span>{x.args?.version ? <button className="link" onClick={() => r.push(`/studio/${x.args!.process}/${x.args!.version}/lifecycle`)}>{t("Open the micro app")}</button>
          : x.tab && <button className="link" onClick={() => open(x.tab!)}>{t("Put it right")}</button>}</li>))}</ul>
    </section>}
    <section className="card">
      <h3>{d.live ? t("What changes for people") : t("First release")}</h3>
      {d.live ? diff.length ? <ul className="ap-diff">{diff.map((x, i) => <li key={i}>{x}</li>)}</ul> : <p className="muted">{t("Nothing differs from the release in use. Pages and dashboards are copied again when you publish.")}</p>
        : <p className="muted">{t("When the release is approved, the people you chose can open the app.")}</p>}
      {d.mayDecide && (waiting ?? now) && <LinkedApprovals key={(waiting ?? now)!.no} app={d.key} release={(waiting ?? now)!.no} users={users} first={waiting ? first : undefined} done={() => void act(async () => {})} />}
      {waiting ? <div className="bar">
        {d.mayDecide && (!own || d.solo) && <button className="btn" onClick={() => act(async () => { await first.current?.(); await api.post(`/api/apps/${d.key}/releases/${waiting.no}/approve`, {}); }, `${t("Release")} ${waiting.no} ${t("is in use")}`)}>{t("Approve and publish")}</button>}
        {d.mayDecide && !own && <button className="btn-o" onClick={refuse}>{t("Send back")}</button>}
        {own && <button className="btn-s" onClick={() => act(() => api.post(`/api/apps/${d.key}/releases/${waiting.no}/refuse`, { reason: "" }))}>{t("Withdraw")}</button>}
        {own && !d.solo && <span className="small muted ap-side">{t("Somebody else has to approve it.")}</span>}
      </div> : d.mayEdit && <>
        <Field label={t("Note for the approver (optional)")}><input value={note} onChange={(x) => setNote(x.target.value)} /></Field>
        <div className="bar"><button className="btn" disabled={errors.length > 0} onClick={() => act(() => api.post(`/api/apps/${d.key}/releases`, { note }).then(() => setNote("")), t("Sent for approval"))}>{t("Send for approval")}</button></div></>}
    </section>
    {outside.length > 0 && !!d.live && <section className="card">
      <h3>{t("Cases outside every app")}</h3>
      <p className="small muted">{t("These were opened before the app. Moved in, only people of the app see them, and open work goes to the roles of the app.")}</p>
      {outside.map(([k, n]) => <div className="ap-home" key={k}><span>{nameOf(k)}: {n.toLocaleString()} {t("cases")}</span>
        <button className="btn-s" onClick={async () => { if (await dlg.confirm(`${t("Move into this app")}: ${nameOf(k)}`, { ok: t("Move"), body: <p>{t("They cannot be moved out again.")}</p> })) act(() => api.post(`/api/apps/${d.key}/adopt`, { process: k }), t("Moved")); }}>{t("Move into this app")}</button></div>)}
    </section>}
    {d.releases.length > 0 && <section className="card">
      <h3>{t("Releases")}</h3>
      <div className="tbl-wrap"><table className="tbl"><thead><tr><th>{t("Release")}</th><th>{t("Asked for by")}</th><th>{t("Decided by")}</th><th><span className="sr">{t("Actions")}</span></th></tr></thead><tbody>{d.releases.map((x) => (
        <tr key={x.no}><td className="nw"><b>{t("Release")} {x.no}</b><div className={"small" + (x.status === "live" ? " pb-live" : " muted")}>{t(STATE[x.status])}</div></td>
          <td className="small">{who(x.requestedBy)}, {dt(x.requestedAt)}{x.note && <div className="muted">{x.note}</div>}</td>
          <td className="small">{x.decidedBy && <>{who(x.decidedBy)}, {dt(x.decidedAt)}{x.solo && <div className="muted">{t("asked for and approved by one person")}</div>}{x.reason && <div className="muted">{x.reason}</div>}</>}</td>
          <td className="r">{x.status === "replaced" && d.mayDecide && <button className="link" onClick={() => back(x.no)}>{t("Go back to it")}</button>}</td></tr>))}</tbody></table></div>
    </section>}
    <div className="bar">
      {d.mayEdit && <button className="btn-s" onClick={() => api.download(`/api/apps/${d.key}/export`).catch((x) => setE(x.message))}>{t("Save the whole app as a file")}</button>}
      {d.mayOwn && !!d.live && <button className="btn-s" onClick={async () => { const p = d.status !== "paused"; if (!p || await dlg.confirm(t("Close the app?"), { ok: t("Close the app"), danger: true, body: <p>{t("People cannot open it or its cases until it is opened again. Nothing is deleted.")}</p> })) act(() => api.post(`/api/apps/${d.key}/state`, { paused: p })); }}>{t(d.status === "paused" ? "Open it again" : "Close the app")}</button>}
      {d.mayOwn && !d.live && <button className="btn-s danger" onClick={async () => { if (await dlg.confirm(t("Delete the app?"), { ok: t("Delete"), danger: true })) act(() => api.del(`/api/apps/${d.key}`).then(() => r.push("/designer/apps"))); }}>{t("Delete the app")}</button>}
    </div>
    {dlg.node}
  </>);
}
