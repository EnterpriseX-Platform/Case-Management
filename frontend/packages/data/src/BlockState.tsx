"use client";
// What is said about reading and writing. One place says what goes well, one
// what does not, so a screen reader hears each once.
import type { ReactNode } from "react";
import { t } from "@lowcode/core/i18n";
import type { Trouble } from "./reading";
import type { Outcome } from "./types";
import { useLate } from "./useRun";
import { clock, fill, namesReference, outcomeText } from "./words";
import type { Writing } from "./writing";

/** The number under which an administrator finds it, where the sentence does not say it. */
const Reference = ({ a }: { a: Outcome }) => (a.reference && !namesReference(a) ? <span className="small ox-ref">{fill(t("Reference {reference}"), { reference: a.reference })}</span> : null);
const Again = ({ again }: { again?: () => void }) => (again ? <button type="button" className="btn-s" onClick={again}>{t("Try again")}</button> : null);

/** Nothing newer could be had. at: how old is what still stands below. */
export function ReadTrouble({ bad, system, at, again }: { bad: Trouble; system: string; at?: string; again?: () => void }) {
  return <div className="warn ox-said" role="alert"><div>{bad.words ?? outcomeText(bad, system)}{at && <> {fill(t("This is how it stood at {time}."), { time: clock(at) })}</>} <Reference a={bad} /></div><Again again={again} /></div>;
}

/** Sending it once more can help: nothing was wrong with it. */
const HELPS = new Set(["unreachable", "slow", "busy", "paused", "notsaved"]);
/** What became of a write; what asks for a choice (changed, twice, unknown) is drawn by others. */
export function WriteSaid({ w, system, again, removing }: { w: Writing; system: string; again?: () => void; removing?: boolean }) {
  const late = useLate(w.phase === "sending"), a = w.answer;
  if (w.phase === "sending") return <p className="small muted" role="status">{late ? fill(t("{system} is taking its time"), { system }) : t("Saving…")}</p>;
  if (w.words && w.phase === "said") return <div className="err ox-said" role="alert"><div>{w.words}</div></div>;
  if (!a || !["done", "said", "gone", "fields"].includes(w.phase)) return null;
  if (w.phase === "done" || a.outcome === "rehearsed") return <div className="ok ox-said" role="status"><div>{removing && a.code !== "nothing" && w.phase === "done" ? fill(t("Removed {time}"), { time: clock(a.at ?? w.at) }) : outcomeText({ ...a, at: a.at ?? w.at }, system, true)}</div></div>;
  return <div className="err ox-said" role="alert"><div>{outcomeText(a, system, true)} <Reference a={a} /></div><Again again={HELPS.has(a.outcome) ? again : undefined} /></div>;
}

/** The heights of what will stand here. */
export const Grey = ({ rows = 3, label }: { rows?: number; label?: string }) => <div className="ox-wait" aria-busy="true" aria-label={label}>{Array.from({ length: rows }, (_, i) => <i key={i} className="ox-g" />)}</div>;

/** Real data in a draft: said above everything of the block. */
export const PreviewBand = () => <p className="small ox-band">{t("Real data. Nothing is saved from here.")}</p>;

/** One sentence in place of a block. */
export const Quiet = ({ children }: { children: ReactNode }) => <p className="muted ox-quiet">{children}</p>;
