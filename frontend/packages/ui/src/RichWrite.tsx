"use client";
// A box to write a text in as it will look: headings, bold, lists and links are
// seen, places for data are chips with their names. What is kept is the same
// text with marks that RichText reads.
import { useEffect, useRef, useState } from "react";
import { t } from "@lowcode/core/i18n";
import { linkable } from "./markup";
import { toText, toTree, type Tree } from "./richdom";
import Dropdown from "./Dropdown";
import { RichEdit } from "./RichText";

export type Slot = { value: string; label: string };

function build(x: Tree | string): Node {
  if (typeof x === "string") return document.createTextNode(x);
  const n = document.createElement(x.tag);
  for (const [k, v] of Object.entries(x.attrs ?? {})) if (k !== "href" || linkable(v)) n.setAttribute(k, v);
  x.kids.forEach((y) => n.appendChild(build(y)));
  if (n.dataset.md) { n.contentEditable = "false"; n.className = "rw-tbl"; }
  if (!x.kids.length && ["p", "li", "h2", "h3", "h4"].includes(x.tag)) n.appendChild(document.createElement("br"));
  return n;
}
/** Chips say what they stand for; the caret can stand behind one at the end of a line. */
function chips(box: HTMLElement, slots: Slot[]) {
  box.querySelectorAll<HTMLElement>("[data-slot]").forEach((n) => {
    const s = slots.find((x) => x.value === n.dataset.slot);
    n.contentEditable = "false"; n.className = "rw-chip" + (s ? "" : " bad"); n.textContent = s?.label ?? t("Data that is not there any more");
    if (!n.nextSibling) n.after("\u200b");
  });
}
const html = (s: string) => s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]!);

export default function RichWrite({ value, onChange, rows = 12, label, placeholder, slots }: { value: string; onChange: (v: string) => void; rows?: number; label: string; placeholder?: string; /** data that can be put into the text */ slots?: Slot[] }) {
  const box = useRef<HTMLDivElement>(null), last = useRef<string>(undefined), been = useRef<Range>(undefined);
  const [on, setOn] = useState({ h: false, b: false, ul: false, a: false });
  const [link, setLink] = useState<string>();
  const [marks, setMarks] = useState(false);
  const names = (slots ?? []).map((s) => s.value + s.label).join("|");
  useEffect(() => {
    const b = box.current;
    if (!b) return;
    if (value !== last.current) { b.replaceChildren(...toTree(value, !!slots).map(build)); last.current = value; been.current = undefined; }
    if (!b.firstChild) b.appendChild(build({ tag: "p", kids: [] }));
    if (slots) chips(b, slots);
  }, [value, names, marks]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const look = () => {
      const s = getSelection(), b = box.current;
      if (!s?.rangeCount || !b?.contains(s.anchorNode)) return;
      been.current = s.getRangeAt(0).cloneRange();
      const q = (c: string) => { try { return document.queryCommandState(c); } catch { return false; } };
      const up = (sel: string) => (s.anchorNode instanceof Element ? s.anchorNode : s.anchorNode?.parentElement)?.closest(sel);
      setOn({ h: !!up("h1,h2,h3,h4"), b: q("bold"), ul: q("insertUnorderedList"), a: !!up("a") });
    };
    document.addEventListener("selectionchange", look);
    return () => document.removeEventListener("selectionchange", look);
  }, []);
  if (marks) return <div className="rw"><RichEdit value={value} onChange={onChange} rows={rows} label={label} placeholder={placeholder} slots={slots} /><button type="button" className="link small" onClick={() => { last.current = undefined; setMarks(false); }}>{t("Back to the text as it looks")}</button></div>;
  const read = () => { const b = box.current!; const x = toText(b); last.current = x; if (!b.firstChild) b.appendChild(build({ tag: "p", kids: [] })); onChange(x); };
  /** Back to where the person was; at the end when nobody was in the text yet. */
  const back = () => {
    const b = box.current!, s = getSelection()!;
    b.focus();
    let r = been.current;
    if (!r || !b.contains(r.startContainer)) { r = document.createRange(); r.selectNodeContents(b.lastElementChild ?? b); r.collapse(false); }
    s.removeAllRanges(); s.addRange(r);
  };
  const run = (cmd: string, v?: string) => { back(); document.execCommand("styleWithCSS", false, "false"); document.execCommand(cmd, false, v); read(); };
  const put = (k: string) => { const s = slots?.find((x) => x.value === k); if (s) { run("insertHTML", `<span data-slot="${html(k)}" contenteditable="false" class="rw-chip">${html(s.label)}</span>\u200b`); chips(box.current!, slots!); } };
  const lead = () => {
    const u = (link ?? "").trim(), to = linkable(u) ? u : /^[^\s/]+\.[^\s]+$/.test(u) ? `https://${u}` : "";
    if (!to) return;
    setLink(undefined); back();
    if (getSelection()!.isCollapsed) run("insertHTML", `<a href="${html(to)}">${html(to)}</a>`); else run("createLink", to);
  };
  const tool = (text: string, active: boolean, f: () => void, strong?: boolean) => <button type="button" className={active ? "on" : ""} aria-pressed={active} onMouseDown={(e) => e.preventDefault()} onClick={f}>{strong ? <b>{t(text)}</b> : t(text)}</button>;
  return <div className="re rw">
    <div className="re-bar" role="toolbar" aria-label={t("Formatting")}>
      {tool("Heading", on.h, () => run("formatBlock", on.h ? "p" : "h3"))}
      {tool("Bold", on.b, () => run("bold"), true)}
      {tool("List", on.ul, () => run("insertUnorderedList"))}
      {tool("Link", on.a, () => (on.a ? run("unlink") : setLink(link === undefined ? "" : undefined)))}
      {slots && <Dropdown placeholder="+ Put in data" value={undefined} options={slots} onChange={(k) => k && put(k)} />}
    </div>
    {link !== undefined && <div className="rw-link"><input autoFocus aria-label={t("Web address")} placeholder="https://" value={link} onChange={(e) => setLink(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); lead(); } if (e.key === "Escape") { e.stopPropagation(); setLink(undefined); } }} />
      <button type="button" className="btn-s" disabled={!link.trim()} onClick={lead}>{t("Make a link")}</button></div>}
    <div ref={box} className="rw-t rt" role="textbox" tabIndex={0} aria-multiline aria-label={label} contentEditable suppressContentEditableWarning style={{ minHeight: `${rows * 1.65}em` }} data-ph={value ? undefined : placeholder}
      onFocus={() => document.execCommand("defaultParagraphSeparator", false, "p")} onInput={read}
      onPaste={(e) => { e.preventDefault(); document.execCommand("insertText", false, e.clipboardData.getData("text/plain")); }}
      onDrop={(e) => e.preventDefault()} onClick={(e) => { if ((e.target as HTMLElement).closest("a")) e.preventDefault(); }} />
    <button type="button" className="link small rw-m" onClick={() => setMarks(true)}>{t("Write with marks, for example for a table")}</button>
  </div>;
}
