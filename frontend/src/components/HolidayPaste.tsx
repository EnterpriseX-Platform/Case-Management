"use client";
// Many holidays at once: paste a list or take a file, look at what was read,
// then add it to the calendar. The page saves the calendar as before.
import { useState } from "react";
import { api } from "@/lib/api";
import { date } from "@lowcode/core/format";
import type { HolidayRow } from "@/lib/holidays";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";
import DropZone from "@lowcode/ui/DropZone";
import Modal from "@lowcode/ui/Modal";
import { Err, Field } from "./ui";

export default function HolidayPaste({ have, onAdd, onClose }: { have: string[]; onAdd: (r: HolidayRow[]) => void; onClose: () => void }) {
  const [text, setText] = useState("");
  const [rows, setRows] = useState<HolidayRow[]>();
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const read = (file?: File) => {
    const f = new FormData();
    if (file) f.set("file", file); else f.set("pasted", text);
    setBusy(true); setE(undefined); setRows(undefined);
    api.upload<HolidayRow[]>("/api/holidays/read", f).then(setRows).catch((x) => setE(say(x.message))).finally(() => setBusy(false));
  };
  const good = (rows ?? []).filter((r) => r.date), fresh = good.filter((r) => !have.includes(r.date!)), bad = (rows ?? []).filter((r) => r.problem);
  return <Modal title={t("Add many holidays")} onClose={onClose} footer={<><button className="btn-s" onClick={onClose}>{t("Cancel")}</button>
    <button className="btn" disabled={!good.length} onClick={() => onAdd(good)}>{t("Add to the list")}{fresh.length ? ` (${fresh.length})` : ""}</button></>}>
    <Err e={e} />
    <Field label={t("One holiday per line: the date, then its name")} hint={t("Copied from an announcement or a spreadsheet. For example 13 - 15 เมษายน 2569 วันสงกรานต์")}>
      <textarea rows={6} value={text} onChange={(x) => { setText(x.target.value); setRows(undefined); }} /></Field>
    <button className="btn-s" disabled={busy || !text.trim()} onClick={() => read()}>{t("Read the list")}</button>
    <DropZone accept=".xlsx,.csv" label={t("Or drop an Excel or CSV file here")} onFiles={(f) => read(f[0])} />
    {rows && <div className="in-rows mt" aria-live="polite">
      <table className="tbl"><thead><tr><th>{t("Date")}</th><th>{t("Name")}</th></tr></thead><tbody>
        {good.map((r) => <tr key={r.date}><td>{date(r.date)}</td><td>{r.name}{have.includes(r.date!) && <span className="small muted"> {t("already in the list")}</span>}</td></tr>)}
        {bad.map((r) => <tr key={"x" + r.line} className="hp-no"><td>{t("Row")} {r.line}</td><td>{r.text}<div className="small">{t("Left out")}: {t(r.problem!)}</div></td></tr>)}
      </tbody></table></div>}
  </Modal>;
}
