"use client";
// What became of the e-mails of the organisation, and the test mode in which
// all of them go to one address.
import { useState } from "react";
import { api } from "@/lib/api";
import { dt } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { useLoad } from "@lowcode/core/useLoad";
import { Err, Field } from "./ui";

type Line = { id: string; at: string; to: string; went?: string; subject: string; status: "sent" | "none" | "waiting" | "failed"; attempts?: number; next?: string; error?: string };
type Log = { ready: boolean; days: number; waiting: number; failed: number; list: Line[] };
const STATUS: Record<Line["status"], string> = { sent: "Sent", none: "Thrown away: no mail server", waiting: "Waiting", failed: "Given up" };

export function MailLog() {
  const [only, setOnly] = useState("");
  const { data, error, reload } = useLoad(() => api.get<Log>(`/api/mail/log${only ? `?status=${only}` : ""}`), [only]);
  const n = (x: string) => (x === "waiting" ? data?.waiting : x === "failed" ? data?.failed : undefined);
  return <>
    <div className="chips-b" role="group" aria-label={t("Status")}>
      {(["", "waiting", "failed", "sent", "none"] as const).map((x) => <button key={x} type="button" className={"chip-b" + (only === x ? " on" : "")} aria-pressed={only === x} onClick={() => setOnly(x)}>{x ? t(STATUS[x]) : t("All e-mails")}{n(x) ? ` ${n(x)}` : ""}</button>)}
      <button type="button" className="link small" onClick={reload}>{t("Refresh")}</button>
    </div>
    <Err e={error} />
    {data && (data.list.length ? <div className="ro-scroll"><table className="tbl">
      <thead><tr><th>{t("Time")}</th><th>{t("Sent to")}</th><th>{t("Subject")}</th><th>{t("Status")}</th></tr></thead>
      <tbody>{data.list.map((x) => <tr key={x.id + x.at}><td className="nw">{dt(x.at)}</td>
        <td>{x.to}{x.went && <div className="small muted">{t("Test mode")}: {x.went}</div>}</td><td>{x.subject}</td>
        <td><span className={"fl-tag fl-tag0" + (x.status === "failed" || x.status === "none" ? " fl-warn" : "")}>{t(STATUS[x.status])}</span>
          {x.status !== "sent" && !!x.attempts && <div className="small muted">{t("Tried")} {x.attempts} {t("times")}{x.next && x.status === "waiting" ? `, ${t("next try")} ${dt(x.next)}` : ""}</div>}
          {x.error && <div className="small">{x.error}</div>}</td></tr>)}</tbody></table></div>
      : <p className="muted">{t("No e-mails here.")}</p>)}
    {data && <p className="small muted">{t("The log is kept for this many days")}: {data.days}. {t("What an e-mail said is not kept.")}</p>}
  </>;
}

export function TestMode({ value, onChange }: { value?: string; onChange: (x?: string) => void }) {
  const [on, setOn] = useState(!!value);
  return (
    <div className="fl-test">
      <label className="chk"><input type="checkbox" checked={on} onChange={(x) => { setOn(x.target.checked); if (!x.target.checked) onChange(undefined); }} /><span>{t("Test mode: send all e-mails of this organisation to one address")}</span></label>
      {on && <><Field label={t("Address for tests")}><input type="email" value={value ?? ""} placeholder="test@example.go.th" onChange={(x) => onChange(x.target.value || undefined)} /></Field>
        <p className="small muted">{t("Each one is marked as a test and says who it was meant for. Codes and links for signing in still go to the person themselves.")}</p></>}
    </div>
  );
}
