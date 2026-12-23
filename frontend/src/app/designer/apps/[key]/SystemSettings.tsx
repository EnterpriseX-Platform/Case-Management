"use client";
// One other system: a pause, the addresses it may call from, and a new secret.
import { useState } from "react";
import { api } from "@/lib/api";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "@/components/ui";
import { Toggle } from "@lowcode/ui/Toggle";
import type { System } from "./Systems";

const DAYS = [30, 90, 180, 365], KEEP = [0, 1, 7, 30];

export function SystemSettings({ app, s: first, onClose, onChanged, onSecret }: { app: string; s: System; onClose: () => void; onChanged: () => void; onSecret: (s: System) => void }) {
  const [s, setS] = useState(first);
  const [text, setText] = useState((first.addresses ?? []).join("\n"));
  const [days, setDays] = useState(90);
  const [keep, setKeep] = useState(7);
  const [e, setE] = useState<string>();
  const [msg, setMsg] = useState<string>();
  const [busy, setBusy] = useState(false);
  const path = `/api/apps/${app}/systems/${s.id}`;
  const list = text.split(/[\s,;]+/).filter(Boolean);
  const put = (body: object) => { setBusy(true); setMsg(undefined); setE(undefined);
    api.put<System>(path, body).then((x) => { setS(x); setText((x.addresses ?? []).join("\n")); setMsg(t("Saved")); onChanged(); }).catch((x) => setE(say(x.message))).finally(() => setBusy(false)); };
  const renew = () => { setBusy(true); api.post<System>(`${path}/secret`, { days, keep }).then(onSecret).catch((x) => { setE(say(x.message)); setBusy(false); }); };
  const add = (ip: string) => setText([...list, ip].join("\n"));
  return <Modal title={s.name} onClose={onClose} footer={<button className="btn-s" onClick={onClose}>{t("Close")}</button>}>
    <Err e={e} />{msg && <div className="ok" role="status">{msg}</div>}
    <Toggle label={t("Paused: its calls are refused until you switch this off")} on={!!s.paused} disabled={busy} set={(on) => put({ paused: on })} />
    <section className="mt"><h3>{t("Where it may call from")}</h3>
      <Field label={t("Addresses of computers or networks, one per line")} hint={t("Empty = from anywhere. For example 203.0.113.7 or 203.0.113.0/24")}><textarea className="mono" rows={3} value={text} onChange={(x) => setText(x.target.value)} /></Field>
      {s.lastFrom && <p className="small muted">{t("Last used from")} {s.lastFrom} {s.lastUsed && date(s.lastUsed)} {!list.includes(s.lastFrom) && <button className="link" onClick={() => add(s.lastFrom!)}>{t("Add this address")}</button>}</p>}
      {s.refusedFrom && <p className="small warn">{t("Refused, because the address is not in the list")}: {s.refusedFrom} {!list.includes(s.refusedFrom) && <button className="link" onClick={() => add(s.refusedFrom!)}>{t("Add this address")}</button>}</p>}
      <button className="btn-s" disabled={busy || list.join() === (s.addresses ?? []).join()} onClick={() => put({ addresses: list })}>{t("Save the addresses")}</button></section>
    <section className="mt"><h3>{t("A new secret")}</h3>
      <p className="small muted">{t("Works until")} {date(s.expires)}. {t("Make a new one before it ends, or when somebody may have seen it.")}</p>
      <div className="row2">
        <Field label={t("The new secret works for")}><Dropdown value={String(days)} options={DAYS.map((d) => ({ value: String(d), label: `${d} ${t("days")}` }))} onChange={(v) => v && setDays(Number(v))} /></Field>
        <Field label={t("The old one still works for")}><Dropdown value={String(keep)} options={KEEP.map((d) => ({ value: String(d), label: d ? `${d} ${t("days")}` : t("Not at all: it ends at once") }))} onChange={(v) => v && setKeep(Number(v))} /></Field>
      </div>
      <button className="btn-s" disabled={busy} onClick={renew}>{t("Make a new secret")}</button></section>
  </Modal>;
}
