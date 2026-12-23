"use client";
// The words of a block. On a page they are only text; in the page editor the
// same words are written where they stand.
import { createContext, useContext, useEffect, useRef, useState } from "react";
import { currentLang, t } from "@/lib/i18n";
import type { PageButton, Widget } from "@/lib/api";
import RichText, { RichEdit } from "@lowcode/ui/RichText";

export type Item = NonNullable<Widget["items"]>[number];
export type Lang = "th" | "en";
/** The block that is being written: its words go through set. */
export type Edit = { w: Widget; lang: Lang; set: (p: Partial<Widget>) => void };
export const Editing = createContext<Edit | null>(null);
export const useEdit = () => useContext(Editing);

type Of = Pick<Item, "title" | "titleEn" | "text" | "textEn">;
const KEY = { title: { th: "title", en: "titleEn" }, text: { th: "text", en: "textEn" } } as const;
/** A text in the language of the reader, or the other one when it is missing. */
export function say(of: Of, k: "title" | "text", lang: Lang = currentLang() === "th" ? "th" : "en"): string {
  const o = lang === "th" ? "en" : "th";
  return of[KEY[k][lang]] || of[KEY[k][o]] || "";
}

/** In a list of the block (its items or buttons) at this place; without: of the block itself. */
export type Place = { list: "items" | "buttons"; i: number };
export function put(w: Widget, at: Place | undefined, p: Partial<Item> & Partial<PageButton>): Partial<Widget> {
  if (!at) return p as Partial<Widget>;
  return { [at.list]: ((w[at.list] ?? []) as object[]).map((x, n) => (n === at.i ? { ...x, ...p } : x)) } as Partial<Widget>;
}
const own = (of: Of, k: "title" | "text", lang: Lang) => of[KEY[k][lang]] ?? "";

type P = { of: Of; k: "title" | "text"; at?: Place; /** what one is to write here, in English */ ph: string; /** used when nothing is written */ usual?: string };
/** Whether there is anything to draw: words, or a place to write them. */
export const useWritten = (of: Of, k: "title" | "text") => !!useEdit() || !!say(of, k);

export default function Words({ of, k, at, ph, usual }: P) {
  const e = useEdit();
  return e ? <Line key={e.lang + (at ? at.list + at.i : "")} e={e} of={of} k={k} at={at} ph={ph} usual={usual} /> : <>{say(of, k) || usual}</>;
}

function Line({ e, of, k, at, ph, usual }: P & { e: Edit }) {
  const el = useRef<HTMLSpanElement>(null), v = own(of, k, e.lang), last = useRef(v);
  // the browser owns the text while one writes; it is put in again only when it was changed elsewhere (undo)
  useEffect(() => { const x = el.current; if (x && (v !== last.current || !x.dataset.on)) { x.textContent = v; x.dataset.on = "1"; last.current = v; } }, [v]);
  const other = say(of, k, e.lang) || usual || "";
  const take = () => { const x = (el.current!.innerText ?? "").replace(/\u00a0/g, " ").replace(/\n+$/, ""); last.current = x; if (!x) el.current!.textContent = ""; e.set(put(e.w, at, { [KEY[k][e.lang]]: x || undefined })); };
  return <span ref={el} className="wr" role="textbox" tabIndex={0} contentEditable="plaintext-only" suppressContentEditableWarning spellCheck={false} aria-label={t(ph)} aria-multiline={k === "text"} data-ph={!v && other ? other : t(ph)}
    onInput={take} onKeyDown={(x) => { if (x.key === "Enter" && !x.nativeEvent.isComposing && k === "title") { x.preventDefault(); el.current!.blur(); } if (x.key !== "Escape") x.stopPropagation(); else el.current!.blur(); }}
    onClick={(x) => x.preventDefault()} onDragStart={(x) => x.preventDefault()} />;
}

/** Longer text with a little formatting. In the editor: press it to write it in a box in its place. */
export function Rich({ of, at, ph, rows = 6 }: { of: Of; at?: Place; ph: string; rows?: number }) {
  const e = useEdit(), [open, setOpen] = useState(false), box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    box.current?.querySelector("textarea")?.focus();
    const away = (x: PointerEvent) => { if (!box.current?.contains(x.target as Node) && !(x.target as HTMLElement).closest?.(".dd-pop")) setOpen(false); };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [open]);
  if (!e) return <RichText text={say(of, "text")} />;
  const v = own(of, "text", e.lang);
  if (open) return <div ref={box} className="wr-box" onKeyDown={(x) => { if (x.key === "Escape") setOpen(false); x.stopPropagation(); }}><RichEdit label={t(ph)} rows={Math.max(rows, v.split("\n").length + 1)} value={v} onChange={(x) => e.set(put(e.w, at, { [KEY.text[e.lang]]: x || undefined }))} /></div>;
  const begin = () => setOpen(true);
  return <div className={"wr wr-rich" + (v ? "" : " wr-none")} role="button" tabIndex={0} aria-label={`${t("Write")}: ${t(ph)}`} onClick={begin} onKeyDown={(x) => { if (x.key === "Enter" || x.key === " ") { x.preventDefault(); x.stopPropagation(); begin(); } }}>
    {v || say(of, "text", e.lang) ? <RichText text={v || say(of, "text", e.lang)} /> : <p>{t(ph)}</p>}</div>;
}
