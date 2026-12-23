"use client";
// What changed between two versions, in words: which part, what about it,
// before and after. The server says it (backend app/worded.go).
import { useState } from "react";
import { api } from "@/lib/api";
import { dur } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { panelWords } from "@lowcode/flow/panel";
import { useLoad } from "@lowcode/core/useLoad";
import Modal from "@lowcode/ui/Modal";
import { Err } from "./ui";

export type SaidRow = { area: string; on?: string; what: string; was?: string; now?: string; kind?: "word" | "time" | "group" | "kind" };

// called as in the form builder and the case data
const ANSWERS: Record<string, string> = { text: "Text", textarea: "Long text", longtext: "Long text", number: "Number", money: "Amount", date: "Date", select: "Dropdown", enum: "Dropdown", multiselect: "Multi-select", radio: "Choice", checkbox: "Checkbox",
  boolean: "Yes / no", file: "File upload", table: "Table (rows)", list: "Table (rows)", user: "User", org: "Organisation", display: "Case value (read-only)", section: "Section heading", consent: "Question for consent", case: "Case of another app", reference: "Case of another app" };
const side = (x: SaidRow, v?: string) => (!v ? "" : x.kind === "word" ? t(v) : x.kind === "time" ? dur(v) : x.kind === "group" ? panelWords(v) || t("One person") : x.kind === "kind" ? t(ANSWERS[v] ?? v) : v);

export function Said({ rows, areas = true }: { rows: SaidRow[]; /** a column with the part of the case type */ areas?: boolean }) {
  const [only, setOnly] = useState("");
  const all = Array.from(new Set(rows.map((x) => x.area))), list = only && all.includes(only) ? rows.filter((x) => x.area === only) : rows;
  if (!rows.length) return <p className="muted">{t("Nothing changed")}</p>;
  return <>
    {areas && all.length > 1 && <div className="chips-b" role="group" aria-label={t("Part")}>{["", ...all].map((a) => <button key={a} type="button" className={"chip-b" + (only === a ? " on" : "")} aria-pressed={only === a} onClick={() => setOnly(a)}>{a ? `${t(a)} ${rows.filter((x) => x.area === a).length}` : t("All parts")}</button>)}</div>}
    <div className="ro-scroll"><table className="tbl fl-said">
      <thead><tr>{areas && <th>{t("Part")}</th>}<th>{t("Where")}</th><th>{t("What changed")}</th><th>{t("Before")}</th><th>{t("Now")}</th></tr></thead>
      <tbody>{list.map((x, i) => {
        const a = side(x, x.was), b = side(x, x.now);
        return <tr key={i}>{areas && <td className="nw small muted">{t(x.area)}</td>}<td>{x.on || "—"}</td><td>{t(x.what)}</td>
          {a || b ? <><td>{a || <span className="muted">{t("nothing set")}</span>}</td><td>{b || <span className="muted">{t("nothing set")}</span>}</td></> : <td colSpan={2} className="small muted">{/(added|removed)$/.test(x.what) ? "" : t("changed")}</td>}</tr>;
      })}</tbody></table></div>
  </>;
}

/** Compares a kept version of a form with the one there now. */
export function FormCompare({ id, from, at, onClose }: { id: string; from: number; at: string; onClose: () => void }) {
  const { data, error } = useLoad(() => api.get<SaidRow[]>(`/api/forms/${id}/changes?from=${from}`), [id, from]);
  return <Modal title={`${t("What changed since")} ${at}`} onClose={onClose} footer={<button className="btn" onClick={onClose}>{t("Close")}</button>}><Err e={error} />{data && <Said rows={data} areas={false} />}</Modal>;
}
