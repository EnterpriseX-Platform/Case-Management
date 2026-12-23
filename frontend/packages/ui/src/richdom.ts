// Between a text with marks (## heading, **bold**, {{place}}) and what stands in
// the box where it is written: headings are large, bold is bold and a place for
// data is a chip with its name. Pure, so that both ways can be tested together.
import { parse, type Block } from "./markup.ts";

export type Tree = { tag: string; attrs?: Record<string, string>; kids: (Tree | string)[] };
/** As much of a node of the page as reading it back needs. */
export type NodeLike = { nodeType: number; nodeName: string; nodeValue: string | null; childNodes: ArrayLike<NodeLike>; getAttribute?: (k: string) => string | null };

const el = (tag: string, kids: Tree["kids"], attrs?: Tree["attrs"]): Tree => ({ tag, kids, ...(attrs ? { attrs } : {}) });
const MARK = /\{\{\s*([\w.-]+)\s*\}\}|\*\*(.+?)\*\*|\*(\S(?:.*?\S)?)\*|\[([^\]]+)\]\(([^()\s]+(?:\([^()\s]*\)[^()\s]*)*)\)/g;

function inline(s: string, slots: boolean): Tree["kids"] {
  const out: Tree["kids"] = [], re = new RegExp(MARK.source, "g");
  let at = 0;
  for (let m = re.exec(s); m; m = re.exec(s)) {
    if (m.index > at) out.push(s.slice(at, m.index));
    if (m[1]) out.push(slots ? el("span", [], { "data-slot": m[1] }) : m[0]);
    else if (m[2]) out.push(el("b", inline(m[2], slots)));
    else if (m[3]) out.push(el("i", inline(m[3], slots)));
    else out.push(el("a", inline(m[4], slots), { href: m[5] }));
    at = m.index + m[0].length;
  }
  if (at < s.length) out.push(s.slice(at));
  return out;
}
const lines = (s: string, slots: boolean) => s.split("\n").flatMap((l, i) => [...(i ? [el("br", [])] : []), ...inline(l, slots)]);
const rows = (r: string[][]) => [r[0], r[0].map(() => "---"), ...r.slice(1)].map((l) => `| ${l.join(" | ")} |`).join("\n");

/** The text as elements. A table stays one piece: it is shown, moved and deleted as a whole. */
export function toTree(text: string, slots: boolean): Tree[] {
  const one = (b: Block): Tree => {
    switch (b.kind) {
      case "h": return el(`h${b.level + 1}`, inline(b.text, slots));
      case "ul": return el("ul", b.items.map((x) => el("li", lines(x, slots))));
      case "ol": return el("ol", b.items.map((x) => el("li", lines(x, slots))), b.start === 1 ? undefined : { start: String(b.start) });
      case "quote": return el("blockquote", lines(b.text, slots));
      case "hr": return el("hr", []);
      case "table": return el("div", [el("table", b.rows.map((r, i) => el("tr", b.rows[0].map((_, j) => el(i ? "td" : "th", inline(r[j] ?? "", slots))))))], { "data-md": rows(b.rows) });
      default: return el("p", lines(b.text, slots));
    }
  };
  return parse(text).map(one);
}

const BLOCK = new Set(["P", "DIV", "H1", "H2", "H3", "H4", "H5", "H6", "UL", "OL", "LI", "BLOCKQUOTE", "HR", "TABLE", "SECTION", "ARTICLE", "PRE"]);
const kids = (n: NodeLike) => Array.from(n.childNodes);
const tag = (n: NodeLike) => (n.nodeType === 1 ? n.nodeName.toUpperCase() : "");
const at = (n: NodeLike, k: string) => n.getAttribute?.(k) ?? null;
const holds = (n: NodeLike): boolean => kids(n).some((x) => BLOCK.has(tag(x)) || holds(x));

/** Marks stand close to the words and never reach over a line. */
const marked = (s: string, m: string) => s.split("\n").map((l) => { const x = /^(\s*)(.*?)(\s*)$/s.exec(l)!; return x[2] ? x[1] + m + x[2] + m + x[3] : l; }).join("\n");
function words(n: NodeLike, on = { b: false, i: false }): string {
  if (n.nodeType === 3) return (n.nodeValue ?? "").replace(/\u200b/g, "").replace(/[\u00a0\n\r\t]/g, " ");
  if (n.nodeType !== 1) return "";
  const k = tag(n), slot = at(n, "data-slot");
  if (slot) return `{{${slot}}}`;
  if (k === "BR") return "\n";
  const bold = !on.b && (k === "B" || k === "STRONG"), slant = !on.i && (k === "I" || k === "EM");
  const s = kids(n).map((x) => words(x, { b: on.b || bold, i: on.i || slant })).join("");
  if (bold) return marked(s, "**");
  if (slant) return marked(s, "*");
  const href = k === "A" ? at(n, "href") : null;
  return href && s.trim() ? `[${s.trim()}](${href})` : s;
}
const tidy = (s: string) => s.split("\n").map((l) => l.trim()).join("\n").replace(/\n{2,}/g, "\n").replace(/^\n+|\n+$/g, "");

/** The text with its marks, read from the box. */
export function toText(root: NodeLike): string {
  const out: string[] = [];
  const add = (s: string) => { if (s.trim()) out.push(s); };
  const walk = (n: NodeLike) => {
    let run = "";
    const flush = () => { add(tidy(run)); run = ""; };
    for (const x of kids(n)) {
      const k = tag(x), raw = at(x, "data-md");
      if (!BLOCK.has(k) && !holds(x)) { run += words(x); continue; }
      flush();
      if (raw) add(raw);
      else if (k === "HR") out.push("---");
      else if (/^H\d$/.test(k)) { const s = tidy(words(x)).replace(/\n/g, " "); if (s) out.push("#".repeat(Math.min(3, Math.max(1, Number(k[1]) - 1))) + " " + s); }
      else if (k === "UL" || k === "OL") {
        const items: string[] = [];
        const each = (l: NodeLike) => { for (const y of kids(l)) { if (tag(y) === "UL" || tag(y) === "OL") each(y); else { const inner = kids(y).filter((z) => tag(z) === "UL" || tag(z) === "OL"); const s = tidy(kids(y).filter((z) => !inner.includes(z)).map((z) => words(z) + (BLOCK.has(tag(z)) ? "\n" : "")).join("") || (y.nodeType === 3 ? words(y) : "")); if (s) items.push(s); inner.forEach(each); } } };
        each(x);
        const from = Number(at(x, "start")) || 1;
        add(items.map((s, i) => (k === "UL" ? "- " : `${from + i}. `) + s.replace(/\n/g, "\n  ")).join("\n"));
      } else if (k === "BLOCKQUOTE") {
        const s = holds(x) ? toText(x).replace(/\n{2,}/g, "\n") : tidy(words(x));
        if (s) out.push(s.split("\n").map((l) => `> ${l}`).join("\n"));
      } else if (holds(x)) walk(x);
      else add(tidy(words(x)));
    }
    flush();
  };
  walk(root);
  return out.join("\n\n");
}
