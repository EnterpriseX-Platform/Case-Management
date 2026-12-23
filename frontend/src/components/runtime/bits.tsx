"use client";
// Small things the pages about the cluster share.
import { useState } from "react";
import { t } from "@/lib/i18n";
import { cpu, FULL, hasWords, How, Known, Load, memory, partName, put, share, since, Trouble } from "@/lib/runtime";

/** A state: a word, with a dot that only helps to find it. */
export const State = ({ h, at }: { h: How; at?: string }) => <><span className={`ru-s ru-${h.tone}`}>{h.word}</span>
  {(h.why || (at && h.since)) && h.tone !== "ok" && <span className="small muted ru-why">{h.why}{at && h.since && <> {put(t("since {when}"), { when: since(h.since, at) })}</>}</span>}</>;

/** What a part is called, its technical name small under it. */
export const Named = ({ name }: { name: string }) => <>{partName(name)}{hasWords(name) && <span className="small muted ru-tech">{name}</span>}</>;

/** Something used, against what may be used. */
export function Used({ load, what }: { load?: Load; what: "cpu" | "memory" }) {
  if (!load) return <span className="muted">-</span>;
  const say = what === "cpu" ? cpu : memory, p = share(load.use, load.limit);
  if (p === undefined) return <>{say(load.use)}<span className="small muted ru-tech">{t("no limit")}</span></>;
  return <><span className={what === "memory" && p >= FULL ? "ru-full" : undefined}>{p}%</span><span className="small muted ru-tech">{put(t("{a} of {b}"), { a: say(load.use), b: say(load.limit!) })}</span></>;
}

export function Copy({ text, label }: { text: string | (() => string); label?: string }) {
  const [ok, setOk] = useState<boolean>();
  const run = () => (navigator.clipboard ? navigator.clipboard.writeText(typeof text === "string" ? text : text()) : Promise.reject(new Error()))
    .then(() => setOk(true), () => setOk(false)).finally(() => setTimeout(() => setOk(undefined), 4000));
  return <button type="button" className="btn-s" onClick={run}><span role="status">{ok === undefined ? label ?? t("Copy") : t(ok ? "Copied" : "The browser did not let the page copy. Select the text and copy it.")}</span></button>;
}

/** Something to type where the cluster is run. */
export const Command = ({ text }: { text: string }) => <div className="ru-cmd"><pre tabIndex={0}>{text}</pre><Copy text={text} /></div>;

/** What went wrong with an answer, in words, and in those of the cluster for who runs it. */
export const Wrong = ({ e }: { e?: Trouble }) => (e?.text ? <div className="err" role="alert"><div>{e.text}{e.detail && e.kind === "cluster" && <span className="small ru-tech">{e.detail}</span>}</div></div> : null);

/** Why nothing is known about processor and memory, and what to do. */
export function NotMeasured({ k }: { k?: Known }) {
  if (!k || k.ok) return null;
  return <p className="small muted">{t(k.why === "missing" ? "Processor and memory are not measured, because the cluster has no metrics server. k3s brings one; on another cluster it has to be installed."
    : k.why === "refused" ? "Processor and memory are not shown, because the account of the system may not read the measurements. Give it the right with the part read of runtime-access.yaml."
    : "Processor and memory could not be read just now.")}</p>;
}
