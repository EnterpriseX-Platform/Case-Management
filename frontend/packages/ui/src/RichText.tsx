"use client";
// Written text with a little formatting (a safe part of Markdown): headings,
// bold, italic, links, lists, quotes, tables. Never raw HTML.
import { Fragment, useRef } from "react";
import Link from "@lowcode/core/nav";
import { t } from "@lowcode/core/i18n";
import { Fill, onlySlot } from "@lowcode/core/template";
import { linkable, parse } from "./markup";
import Dropdown from "./Dropdown";

function inline(s: string, fill?: Fill): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const re = fill ? /\{\{\s*([\w.-]+)\s*\}\}|\*\*(.+?)\*\*|\*(\S(?:.*?\S)?)\*|\[([^\]]+)\]\(([^()\s]+(?:\([^()\s]*\)[^()\s]*)*)\)|(https?:\/\/[^\s<>"')\]]+)/g : /($^)|\*\*(.+?)\*\*|\*(\S(?:.*?\S)?)\*|\[([^\]]+)\]\(([^()\s]+(?:\([^()\s]*\)[^()\s]*)*)\)|(https?:\/\/[^\s<>"')\]]+)/g;
  let at = 0, m: RegExpExecArray | null, k = 0;
  while ((m = re.exec(s))) {
    if (m.index > at) out.push(s.slice(at, m.index));
    // a value is put in as it is: marks in it are only letters
    if (fill && m[1]) out.push(fill.values[m[1]] ?? "");
    else if (m[2]) out.push(<b key={k++}>{inline(m[2], fill)}</b>);
    else if (m[3]) out.push(<i key={k++}>{inline(m[3], fill)}</i>);
    else {
      const url = m[5] ?? m[6], text = m[4] ? inline(m[4], fill) : m[6];
      out.push(!linkable(url) ? <Fragment key={k++}>{text}</Fragment> : url.startsWith("/") ? <Link key={k++} href={url}>{text}</Link> : <a key={k++} href={url} target="_blank" rel="noopener noreferrer">{text}</a>);
    }
    at = m.index + m[0].length;
  }
  if (at < s.length) out.push(s.slice(at));
  return out;
}
const lines = (s: string, fill?: Fill) => s.split("\n").map((l, i) => <Fragment key={i}>{i > 0 && <br />}{inline(l, fill)}</Fragment>);

export default function RichText({ text, fill }: { text?: string; /** what stands in the places of a template */ fill?: Fill }) {
  return <div className="rt">{parse(text ?? "").map((b, i) => {
    const tb = fill && b.kind === "p" ? fill.tables?.[onlySlot(b.text) ?? ""] : undefined;
    if (tb) return <div key={i} className="tbl-wrap"><table className="tbl"><thead><tr>{tb.head.map((c, j) => <th key={j} className={tb.num[j] ? "num" : ""}>{c}</th>)}</tr></thead>
      <tbody>{tb.rows.map((r, n) => <tr key={n}>{r.map((c, j) => <td key={j} className={tb.num[j] ? "num" : ""}>{c}</td>)}</tr>)}</tbody></table></div>;
    switch (b.kind) {
      case "h": return b.level === 1 ? <h2 key={i}>{inline(b.text, fill)}</h2> : b.level === 2 ? <h3 key={i}>{inline(b.text, fill)}</h3> : <h4 key={i}>{inline(b.text, fill)}</h4>;
      case "ul": return <ul key={i}>{b.items.map((x, j) => <li key={j}>{lines(x, fill)}</li>)}</ul>;
      case "ol": return <ol key={i} start={b.start}>{b.items.map((x, j) => <li key={j}>{lines(x, fill)}</li>)}</ol>;
      case "quote": return <blockquote key={i}>{lines(b.text, fill)}</blockquote>;
      case "hr": return <hr key={i} />;
      case "table": return <div key={i} className="tbl-wrap"><table className="tbl"><thead><tr>{b.rows[0].map((c, j) => <th key={j}>{inline(c, fill)}</th>)}</tr></thead>
        <tbody>{b.rows.slice(1).map((r, n) => <tr key={n}>{b.rows[0].map((_, j) => <td key={j}>{inline(r[j] ?? "", fill)}</td>)}</tr>)}</tbody></table></div>;
      default: return <p key={i}>{lines(b.text, fill)}</p>;
    }
  })}</div>;
}

/** A box to write such text in; the buttons put the marks in. */
export function RichEdit({ value, onChange, rows = 12, label, placeholder, slots }: { value: string; onChange: (v: string) => void; /** data that can be put into the text */ slots?: { value: string; label: string }[]; rows?: number; label?: string; placeholder?: string }) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const been = useRef(false);
  const wrap = (a: string, b: string, sample: string) => {
    const e = ref.current!, s = e.selectionStart, x = value.slice(s, e.selectionEnd) || sample;
    onChange(value.slice(0, s) + a + x + b + value.slice(e.selectionEnd));
    requestAnimationFrame(() => { e.focus(); e.setSelectionRange(s + a.length, s + a.length + x.length); });
  };
  const put = (x: string) => {
    // nobody has been in the text yet: it goes to the end
    const e = ref.current!, s = been.current ? e.selectionStart : value.trimEnd().length + (value.trim() ? 2 : 0), rest = been.current ? value.slice(e.selectionEnd) : "";
    onChange((been.current ? value.slice(0, s) : value.trimEnd() + (value.trim() ? "\n\n" : "")) + x + rest); been.current = true;
    requestAnimationFrame(() => { e.focus(); e.setSelectionRange(s + x.length, s + x.length); });
  };
  const start = (mark: string) => {
    const e = ref.current!, from = value.lastIndexOf("\n", e.selectionStart - 1) + 1, end = Math.max(from, e.selectionEnd);
    const part = value.slice(from, end).split("\n").map((l) => mark + l).join("\n");
    onChange(value.slice(0, from) + part + value.slice(end));
    requestAnimationFrame(() => { e.focus(); e.setSelectionRange(from + part.length, from + part.length); });
  };
  return <div className="re">
    <div className="re-bar" role="toolbar" aria-label={t("Formatting")}>
      <button type="button" onClick={() => start("## ")}>{t("Heading")}</button>
      <button type="button" onClick={() => wrap("**", "**", t("bold"))}><b>{t("Bold")}</b></button>
      <button type="button" onClick={() => start("- ")}>{t("List")}</button>
      <button type="button" onClick={() => wrap("[", "](https://)", t("text of the link"))}>{t("Link")}</button>
      {slots && <Dropdown placeholder="+ Put in data" value={undefined} options={slots} onChange={(k) => k && put(`{{${k}}}`)} />}
    </div>
    <textarea onFocus={() => { been.current = true; }} ref={ref} aria-label={label} rows={rows} value={value} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} />
  </div>;
}
