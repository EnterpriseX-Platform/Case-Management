"use client";
// What differs between two versions. The values of settings are never shown:
// the server does not send them.
import { useState } from "react";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { Change, changeHow, changeName, put, Revision, tagIn, versionOf } from "@/lib/runtime";
import { Err, Field } from "@/components/ui";
import Dropdown from "@lowcode/ui/Dropdown";
import Modal from "@lowcode/ui/Modal";
import { useLoad } from "@lowcode/core/useLoad";

export function ChangeTable({ list }: { list: Change[] }) {
  if (!list.length) return <p className="muted">{t("Nothing differs in how the part is set up.")}</p>;
  const say = (c: Change, x?: string) => (x ? (c.what === "image" ? tagIn(x) : x) : "-"), several = new Set(list.map((x) => x.container ?? "")).size > 1;
  return <table className="tbl ru-t"><thead><tr><th>{t("What")}</th><th>{t("Before")}</th><th>{t("After")}</th></tr></thead>
    <tbody>{list.map((c, i) => <tr key={i}><td>{changeName(c)}{several && c.container && <span className="small muted ru-tech">{c.container}</span>}</td>
      {c.from || c.to ? <><td data-l={t("Before")} className="ru-v">{say(c, c.from)}</td><td data-l={t("After")} className="ru-v">{say(c, c.to)}</td></> : <td colSpan={2}>{changeHow(c)}{c.what !== "image" && <span className="muted">, {t("the value is not shown")}</span>}</td>}</tr>)}</tbody></table>;
}

export default function Compare({ name, items, a: first, b: second, onClose }: { name: string; items: Revision[]; a: number; b: number; onClose: () => void }) {
  const [a, setA] = useState(first), [b, setB] = useState(second);
  const { data, error } = useLoad(() => (a === b ? Promise.resolve([]) : api.get<Change[] | null>(`/api/platform/runtime/deployments/${name}/compare?a=${a}&b=${b}`)), [a, b]);
  const options = items.map((x) => ({ value: String(x.no), label: versionOf(x), hint: x.running ? t("In use") : put(t("no. {no}"), { no: x.no }) }));
  const pick = (label: string, v: number, set: (n: number) => void) => <Field label={label}><Dropdown a={{ "aria-label": label }} options={options} value={String(v)} onChange={(x) => x && set(Number(x))} /></Field>;
  return <Modal sheet title={t("Compare versions")} onClose={onClose} footer={<button className="btn-o" onClick={onClose}>{t("Close")}</button>}>
    <div className="ru-2">{pick(t("Before"), a, setA)}{pick(t("After"), b, setB)}</div>
    <Err e={error} />{data === undefined ? !error && <p className="muted" role="status">{t("Loading…")}</p> : <ChangeTable list={data ?? []} />}
  </Modal>;
}
