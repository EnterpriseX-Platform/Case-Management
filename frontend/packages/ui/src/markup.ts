// Reads text with a little formatting into blocks. No HTML goes through.
export type Block = { kind: "p" | "quote"; text: string } | { kind: "h"; level: number; text: string } | { kind: "ul"; items: string[] }
  | { kind: "ol"; items: string[]; start: number } | { kind: "hr" } | { kind: "table"; rows: string[][] };

/** The words alone, on one line. */
export const plainText = (src: string) => parse(src).flatMap((b) => (b.kind === "hr" ? [] : b.kind === "table" ? b.rows.map((r) => r.join(" ")) : "items" in b ? b.items : [b.text]))
  .join(" ").replace(/\[([^\]]+)\]\([^)]*\)/g, "$1").replace(/[*_`]+/g, "").replace(/\s+/g, " ").trim();

/** Addresses a text may lead to: web pages, mail, telephone, pages of this system. */
export const linkable = (u: string) => /^(https?:\/\/|mailto:|tel:)/i.test(u) || (/^\//.test(u) && !/^\/[/\\]/.test(u));

const cells = (l: string) => l.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());

export function parse(src: string): Block[] {
  const out: Block[] = [], ls = src.replace(/\r\n?/g, "\n").split("\n");
  for (let i = 0; i < ls.length;) {
    const l = ls[i];
    let m: RegExpExecArray | null;
    if (!l.trim()) { i++; continue; }
    if ((m = /^(#{1,3})\s+(.+)$/.exec(l))) { out.push({ kind: "h", level: m[1].length, text: m[2] }); i++; continue; }
    if (/^\s*(-{3,}|\*{3,})\s*$/.test(l)) { out.push({ kind: "hr" }); i++; continue; }
    if (/^\s*\|.*\|\s*$/.test(l) && /^\s*\|[\s:|-]+\|\s*$/.test(ls[i + 1] ?? "")) {
      const rows = [cells(l)];
      for (i += 2; i < ls.length && /^\s*\|/.test(ls[i]); i++) rows.push(cells(ls[i]));
      out.push({ kind: "table", rows });
      continue;
    }
    const list = /^\s*(?:([-*•])|(\d+)[.)])\s+(.*)$/;
    if ((m = list.exec(l))) {
      const num = !!m[2], start = Number(m[2] ?? 1), items: string[] = [];
      for (; i < ls.length && ls[i].trim(); i++) {
        const x = list.exec(ls[i]);
        if (x) { if (!!x[2] !== num) break; items.push(x[3]); } else if (/^\s{2,}/.test(ls[i])) items[items.length - 1] += "\n" + ls[i].trim(); else break;
      }
      out.push(num ? { kind: "ol", items, start } : { kind: "ul", items });
      continue;
    }
    if (/^>\s?/.test(l)) {
      const x: string[] = [];
      for (; i < ls.length && /^>\s?/.test(ls[i]); i++) x.push(ls[i].replace(/^>\s?/, ""));
      out.push({ kind: "quote", text: x.join("\n") });
      continue;
    }
    const x = [l];
    for (i++; i < ls.length && ls[i].trim() && !/^(#{1,3}\s|>|\s*\|.*\|\s*$|\s*(?:[-*•]|\d+[.)])\s)/.test(ls[i]); i++) x.push(ls[i]);
    out.push({ kind: "p", text: x.join("\n") });
  }
  return out;
}
