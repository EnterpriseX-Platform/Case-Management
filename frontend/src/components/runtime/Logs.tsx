"use client";
// The log of a part: which copies, since when, what to look for; the lines
// themselves, and following them.
import { memo, useEffect, useMemo, useRef, useState } from "react";
import { Copy, Wrong } from "./bits";
import { useLog } from "./useLog";
import Nothing from "@/components/Nothing";
import { t } from "@/lib/i18n";
import { idOf, partName, podHow, put, Workloads } from "@/lib/runtime";
import { asText, hits, Line, pieces, samePiece, shortPod } from "@/lib/runtimelog";
import { say } from "@/lib/say";
import Dropdown from "@lowcode/ui/Dropdown";

const SINCE: [string, string][] = [["15m", "Last 15 minutes"], ["1h", "Last hour"], ["6h", "Last 6 hours"], ["24h", "Last 24 hours"], ["all", "As far as it is kept"]];
const two = (n: number) => String(n).padStart(2, "0");
/** The time of a line, with its day when that is not today. */
const clock = (iso: string, today: string) => { const d = new Date(iso); return `${d.toDateString() === today ? "" : `${two(d.getDate())}/${two(d.getMonth() + 1)} `}${two(d.getHours())}:${two(d.getMinutes())}:${two(d.getSeconds())}.${String(d.getMilliseconds()).padStart(3, "0")}`; };

/** A hundred lines; drawn again only when one of them changed. */
const Piece = memo(function Piece({ lines, find, several }: { lines: Line[]; find: string; several: boolean }) {
  const today = new Date().toDateString();
  return <div className="ru-piece">{lines.map((x) => <div key={x.id} className={x.bad ? "ru-l ru-l-bad" : "ru-l"}><time title={x.at}>{clock(x.at, today)}</time>{several && <span className="ru-pod" title={x.pod}>{shortPod(x.pod)}</span>}<span>{hits(x.text, find).map((y, i) => (i % 2 ? <mark key={i}>{y}</mark> : y))}</span></div>)}</div>;
}, (a, b) => a.find === b.find && a.several === b.several && samePiece(a.lines, b.lines));

export default function Logs({ d, part, pod, go }: { d: Workloads; part?: string; pod?: string; go: (part: string, pod?: string) => void }) {
  const w = d.items.find((x) => idOf(x) === part) ?? d.items[0];
  const [since, setSince] = useState("1h"), [typed, setTyped] = useState(""), [search, setSearch] = useState(""), [errors, setErrors] = useState(false), [previous, setPrevious] = useState(false), [container, setContainer] = useState<string>();
  const [follow, setFollow] = useState(true), [turn, setTurn] = useState(0), [below, setBelow] = useState(0);
  const box = useRef<HTMLDivElement>(null), find = useRef<HTMLInputElement>(null), stick = useRef(true), seen = useRef(0), top = useRef(0);
  const pods = w?.pods ?? [], known = !!pod && pods.some((x) => x.name === pod), fell = pods.filter((x) => (!known || x.name === pod) && x.restarts > 0), before = previous && fell.length > 0;
  const chosen = (before ? fell : pods.filter((x) => !known || x.name === pod)).map((x) => x.name), containers = [...new Set(pods.flatMap((x) => x.containers.map((c) => c.name)))];
  const s = useLog(chosen, { since: since === "all" || before ? "" : since, search, previous: before, container: containers.length > 1 ? container ?? containers[0] : undefined }, follow, turn);
  const shown = useMemo(() => (errors ? s.lines.filter((x) => x.bad) : s.lines), [s.lines, errors]), parts = useMemo(() => pieces(shown), [shown]), bad = useMemo(() => s.lines.reduce((n, x) => n + (x.bad ? 1 : 0), 0), [s.lines]);
  const several = chosen.length > 1, last = shown[shown.length - 1]?.id ?? -1;

  useEffect(() => { const id = setTimeout(() => setSearch(typed.trim()), 500); return () => clearTimeout(id); }, [typed]);
  useEffect(() => { stick.current = true; setPrevious(false); setContainer(undefined); }, [part, pod]);
  useEffect(() => { stick.current = true; }, [s.of]); // another question begins at its newest line
  const down = () => { stick.current = true; seen.current = last; setBelow(0); if (box.current) box.current.scrollTop = box.current.scrollHeight; };
  useEffect(() => { // who reads further up is left there, and told what came
    if (stick.current) { down(); const id = requestAnimationFrame(down); return () => cancelAnimationFrame(id); }
    setBelow(shown.reduce((n, x) => n + (x.id > seen.current ? 1 : 0), 0));
  }, [shown]); // eslint-disable-line react-hooks/exhaustive-deps
  const scrolled = () => {
    // pieces take their real height only when they are seen, so only going up counts as reading on
    const el = box.current!, up = el.scrollTop < top.current - 2;
    top.current = el.scrollTop;
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 40) { stick.current = true; seen.current = last; setBelow(0); }
    else if (up && stick.current) { stick.current = false; seen.current = last; }
  };
  const keys = (e: React.KeyboardEvent) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "/") { e.preventDefault(); find.current?.focus(); }
    if (e.key === " " && !before) { e.preventDefault(); setFollow(!follow); }
    if (e.key === "End") { e.preventDefault(); down(); }
    if (e.key === "Home") { e.preventDefault(); box.current!.scrollTop = 0; }
  };
  const save = () => {
    const url = URL.createObjectURL(new Blob([asText(shown, several)], { type: "text/plain;charset=utf-8" })), a = document.createElement("a");
    a.href = url; a.download = `${known ? pod : w.name}-${d.at.slice(0, 16).replace(/[:T]/g, "-")}.log`; a.click();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  };
  if (!w) return <Nothing title={t("No part of the system is known yet")} />;
  const label = (x: string) => ({ "aria-label": x });
  const nothing = s.note ? say(s.note) : errors && s.lines.length ? t("No errors in these lines.") : search ? t("No line has this text in the time chosen.") : t("Nothing was written in the time chosen.");
  return <section className="ru-log">
    <div className="ru-tools">
      <Dropdown a={label(t("Part of the system"))} options={d.items.map((x) => ({ value: idOf(x), label: partName(x.name), hint: x.name }))} value={idOf(w)} onChange={(v) => v && go(v)} />
      <Dropdown a={label(t("Copy (pod)"))} options={[{ value: "", label: put(t("All copies ({n})"), { n: pods.length }) }, ...pods.map((x) => ({ value: x.name, label: shortPod(x.name), hint: podHow(x, d.at).word }))]} value={known ? pod : ""} placeholder={put(t("All copies ({n})"), { n: pods.length })} onChange={(v) => go(idOf(w), v || undefined)} />
      {containers.length > 1 && <Dropdown a={label(t("Program in the copy"))} options={containers.map((x) => ({ value: x, label: x }))} value={container ?? containers[0]} onChange={(v) => v && setContainer(v)} />}
      <Dropdown a={label(t("Since when"))} disabled={before} options={SINCE.map(([value, x]) => ({ value, label: t(x) }))} value={since} onChange={(v) => v && setSince(v)} />
      <input ref={find} type="search" aria-label={t("Search in the log")} placeholder={t("Search in the log")} maxLength={60} value={typed} onChange={(x) => setTyped(x.target.value)} onKeyDown={(x) => { if (x.key === "Enter") { setSearch(typed.trim()); box.current?.focus(); } }} />
    </div>
    <div className="ru-tools ru-tools2">
      <label className="ru-ck"><input type="checkbox" checked={errors} onChange={(x) => setErrors(x.target.checked)} /><span>{t("Only errors")}{bad > 0 && ` (${bad.toLocaleString()})`}</span></label>
      {fell.length > 0 && <label className="ru-ck"><input type="checkbox" checked={before} onChange={(x) => setPrevious(x.target.checked)} /><span>{t("Before the last restart")}</span></label>}
      <span className="ru-sp" />
      {before ? <button className="btn-s" onClick={() => setTurn(turn + 1)}>{t("Refresh")}</button> : <button className="btn-s" aria-pressed={follow} onClick={() => setFollow(!follow)}>{t(follow ? "Stop following" : "Follow new lines")}</button>}
      <Copy label={t("Copy the lines")} text={() => asText(shown, several)} /><button className="btn-s" disabled={!shown.length} onClick={save}>{t("Save as a file")}</button>
    </div>
    <Wrong e={s.trouble} />
    <div className="ru-lines" ref={box} tabIndex={0} role="region" aria-label={t("Lines of the log")} onScroll={scrolled} onKeyDown={keys}>
      {s.cut && <p className="muted ru-first">{t("Older lines are left out. Choose a shorter time or search to see them.")}</p>}
      {parts.map((x) => <Piece key={x.key} lines={x.lines} find={search} several={several} />)}
      {!shown.length && !s.trouble && <p className="muted ru-first" role="status">{s.of === undefined ? t("Loading…") : nothing}</p>}
    </div>
    <div className="ru-foot small muted"><span role="status">{put(t("{n} lines"), { n: shown.length.toLocaleString() })}{before ? "" : `, ${t(s.away ? "no answer just now, the page keeps asking" : follow ? "new lines appear by themselves" : "not following")}`}{s.gone.length > 0 && `. ${put(t("Not in the cluster any more: {names}"), { names: s.gone.map(shortPod).join(", ") })}`}</span>
      {below > 0 && <button className="btn-s" onClick={down}>{put(t("{n} new lines below"), { n: below.toLocaleString() })}</button>}
      <span className="ru-keys">{t("Keys in the lines: / searches, the space bar stops and follows, End goes to the newest.")}</span></div>
    <p className="small muted">{t("Logs can hold personal data. Opening one is kept in the audit log. Passwords, ID card numbers and most of an e-mail address are hidden.")}</p>
  </section>;
}
