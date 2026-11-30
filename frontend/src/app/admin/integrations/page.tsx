"use client";
// Integrations: webhooks that tell other systems about case events, and the
// deliveries that are waiting or gave up.
import { t } from "@/lib/i18n";
import { useState } from "react";
import { api, ProcessDef } from "@/lib/api";
import { dt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { useDialog } from "@/components/useDialog";
import Dropdown from "@/components/Dropdown";
import { Err, Page } from "@/components/ui";

type Hook = { id?: string; name: string; url: string; events: string[]; processKeys?: string[]; secret?: string; includeData?: boolean; active: boolean; lastAt?: string; lastStatus?: string; lastError?: string };
type Msg = { id: string; kind: string; to: string; subject: string; status: string; attempts: number; nextRunAt: string; lastError?: string };
const EVENT_LABEL: Record<string, string> = {
  "case.started": "Case started", "case.stage_changed": "Stage changed", "case.completed": "Case completed", "case.cancelled": "Case cancelled",
  "work.created": "Work created", "work.completed": "Work completed", "incident.raised": "Incident raised",
};

export default function Integrations() {
  const dlg = useDialog();
  const { data: hooks, reload, error } = useLoad(() => api.get<Hook[]>("/api/webhooks"));
  const { data: ext } = useLoad(() => api.get<{ events: string[]; actions: string[] }>("/api/extensions"));
  const { data: procs } = useLoad(() => api.get<ProcessDef[]>("/api/processes"));
  const { data: failed, reload: reloadFailed } = useLoad(() => api.get<Msg[]>("/api/deliveries?status=failed"));
  const { data: waiting } = useLoad(() => api.get<Msg[]>("/api/deliveries?status=pending"));
  const [edit, setEdit] = useState<Hook | null>(null);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const events = ext?.events ?? Object.keys(EVENT_LABEL);
  const save = () => edit && api.put<Hook>(`/api/webhooks/${edit.id ?? "new"}`, edit).then(() => { setEdit(null); setMsg(t("Saved")); reload(); }).catch((x) => setE(x.message));
  const remove = async (h: Hook) => {
    if (await dlg.confirm(`${t("Delete webhook")}: ${h.name}`, { ok: t("Delete"), danger: true })) api.del(`/api/webhooks/${h.id}`).then(reload).catch((x) => setE(x.message));
  };
  const test = (h: Hook) => api.post(`/api/webhooks/${h.id}/test`).then(() => setMsg(`${t("Test event queued for")} ${h.name}`)).catch((x) => setE(x.message));

  return (
    <Page title={t("Integrations")} actions={<>
      {msg && <span className="small th-ok">{msg}</span>}
      <button className="btn" onClick={() => setEdit({ name: "", url: "https://", events: ["case.completed"], active: true })}>+ {t("Webhook")}</button>
    </>}>
      {dlg.node}
      <Err e={error ?? e} />
      {edit && (
        <section className="card ig-edit">
          <h3>{edit.id ? edit.name : t("New webhook")}</h3>
          <div className="ar-grid">
            <label className="fb-prop"><span>{t("Name")}</span><input value={edit.name} onChange={(x) => setEdit({ ...edit, name: x.target.value })} /></label>
            <label className="fb-prop"><span>URL</span><input className="mono" value={edit.url} onChange={(x) => setEdit({ ...edit, url: x.target.value })} /></label>
          </div>
          <div className="fb-prop"><span>{t("Events")}</span>
            <div className="ig-events">{events.map((ev) => (
              <label key={ev} className="ig-ev"><input type="checkbox" checked={edit.events.includes(ev)}
                onChange={(x) => setEdit({ ...edit, events: x.target.checked ? [...edit.events, ev] : edit.events.filter((y) => y !== ev) })} />{t(EVENT_LABEL[ev] ?? ev)}</label>
            ))}</div>
          </div>
          <div className="ar-grid">
            <label className="fb-prop"><span>{t("Case types (empty = all)")}</span>
              <Dropdown multiple options={(procs ?? []).map((p) => ({ value: p.key, label: p.name }))} value={edit.processKeys ?? []} onChange={(v: any) => setEdit({ ...edit, processKeys: v })} /></label>
            <label className="fb-prop"><span>{t("Signing secret name")}</span><input className="mono" value={edit.secret ?? ""} placeholder="erp_hook" onChange={(x) => setEdit({ ...edit, secret: x.target.value || undefined })} />
              {edit.secret && <span className="small muted mono">CM_SECRET_{edit.secret.toUpperCase().replace(/[-.]/g, "_")}</span>}</label>
          </div>
          <button type="button" className="fb-toggle" onClick={() => setEdit({ ...edit, includeData: !edit.includeData })}><span>{t("Include case data")}</span><i className={edit.includeData ? "on" : ""} /></button>
          <button type="button" className="fb-toggle" onClick={() => setEdit({ ...edit, active: !edit.active })}><span>{t("Active")}</span><i className={edit.active ? "on" : ""} /></button>
          <div className="bar mt"><button className="btn" onClick={save}>{t("Save")}</button><button className="btn-s" onClick={() => setEdit(null)}>{t("Cancel")}</button></div>
        </section>
      )}

      <section className="card">
        <h3>{t("Webhooks")}</h3>
        {hooks?.length ? (
          <table className="tbl">
            <thead><tr><th>{t("Name")}</th><th>{t("Events")}</th><th>{t("Last delivery")}</th><th /></tr></thead>
            <tbody>{hooks.map((h) => (
              <tr key={h.id} className={h.lastError ? "late" : ""}>
                <td>{h.name}{!h.active && <span className="small muted"> · {t("paused")}</span>}<div className="small muted mono">{h.url}</div></td>
                <td className="small">{h.events.map((ev) => t(EVENT_LABEL[ev] ?? ev)).join(", ")}</td>
                <td className="small nw">{h.lastAt ? <>{dt(h.lastAt)} · {h.lastStatus}{h.lastError && <div className="late-t">{h.lastError}</div>}</> : "—"}</td>
                <td className="nw"><button className="btn-s" onClick={() => test(h)}>{t("Send test")}</button><button className="btn-s" onClick={() => setEdit(h)}>{t("Edit")}</button><button className="btn-s danger" onClick={() => remove(h)}>{t("Delete")}</button></td>
              </tr>
            ))}</tbody>
          </table>
        ) : hooks && <div className="muted">{t("No webhooks yet.")}</div>}
      </section>

      <section className="card mt">
        <h3>{t("Deliveries that gave up")}{failed?.length ? ` · ${failed.length}` : ""}</h3>
        {failed?.length ? (
          <table className="tbl">
            <thead><tr><th>{t("Type")}</th><th>{t("To")}</th><th>{t("Event / subject")}</th><th className="r">{t("Attempts")}</th><th>{t("Error")}</th></tr></thead>
            <tbody>{failed.map((m) => <tr key={m.id}><td>{m.kind}</td><td className="small mono">{m.to}</td><td className="small">{m.subject}</td><td className="r">{m.attempts}</td><td className="small late-t">{m.lastError}</td></tr>)}</tbody>
          </table>
        ) : <div className="muted small">{t("None")}</div>}
        <div className="small muted mt">{t("Waiting to be sent")}: {waiting?.length ?? 0} <button className="link small" onClick={reloadFailed}>{t("Refresh")}</button></div>
      </section>

      {ext?.actions?.length ? (
        <section className="card mt">
          <h3>{t("Extension steps")}</h3>
          <div className="small">{ext.actions.join(", ")}</div>
        </section>
      ) : null}
    </Page>
  );
}
