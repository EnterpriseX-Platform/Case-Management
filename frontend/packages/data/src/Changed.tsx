"use client";
// Somebody else changed the record in the meantime: how it was, how it is and
// what the person wants, with a choice in each line.
import { useMemo, useState } from "react";
import { t } from "@lowcode/core/i18n";
import { chosen, firstPicks, linesOf, type Picks } from "./compare";
import type { Column } from "./types";
import { cellText, headingOf, type Cells } from "./values";

type Three = { columns: Column[]; opened: Cells; now: Cells; sent: Cells };
const words = (c: Column, v: Cells[string]) => cellText(c, v) || "-";

/** Only to look at: what stands there now beside what was typed. */
export function Beside(p: Three) { return <Lines lines={linesOf(p.columns, p.opened, p.now, p.sent)} />; }

function Lines({ lines, picks, set }: { lines: ReturnType<typeof linesOf>; picks?: Picks; set?: (key: string, v: "now" | "yours") => void }) {
  const cell = (key: string, headed: string, label: string, side: "now" | "yours", text: string, open: boolean) => (open && set
    ? <button type="button" aria-pressed={picks?.[key] === side} className={"ox-pick" + (picks?.[key] === side ? " on" : "")} onClick={() => set(key, side)}><span className="sr-only">{headed}, {label}: </span>{text}</button> : text);
  return <div className="cx-wrap wq-scroll"><table className="tbl cx ox-3"><thead><tr><th scope="col">{t("Field")}</th><th scope="col">{t("When you opened it")}</th><th scope="col">{t("Now")}</th><th scope="col">{t("Yours")}</th></tr></thead>
    <tbody>{lines.map((l) => { const h = headingOf(l.column), k = l.column.key; return <tr key={k}><td className="cx-main"><b>{h}</b></td>
      <td data-l={t("When you opened it")}>{words(l.column, l.opened)}</td><td data-l={t("Now")}>{cell(k, h, t("Now"), "now", words(l.column, l.now), l.open)}</td><td data-l={t("Yours")}>{cell(k, h, t("Yours"), "yours", words(l.column, l.yours), l.open)}</td></tr>; })}</tbody></table></div>;
}

export default function Changed({ columns, opened, now, sent, onSave, onTake, onWrite }: Three & { /** what is still to be written */ onSave: (values: Cells) => void; onTake: () => void; onWrite: () => void }) {
  const lines = useMemo(() => linesOf(columns, opened, now, sent), [columns, opened, now, sent]);
  const [picks, setPicks] = useState<Picks>(() => firstPicks(lines)), left = chosen(lines, picks), any = Object.keys(left).length > 0;
  return <div className="ox-changed">
    <Lines lines={lines} picks={picks} set={(k, v) => setPicks((x) => ({ ...x, [k]: v }))} />
    <div className="ox-acts"><button type="button" className="btn" disabled={!any} onClick={() => onSave(left)}>{t("Save this choice")}</button>
      <button type="button" className="btn-o" onClick={onTake}>{t("Take the current record")}</button><button type="button" className="link" onClick={onWrite}>{t("Go on writing")}</button></div>
  </div>;
}
