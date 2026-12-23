// Takes out of the style sheets of the application what a set of sources uses,
// so that a rule is written once.

/** The rules of a sheet: [{ head, body }]; body is text, or rules inside @media. */
export function rules(css) {
  const s = css.replace(/\/\*[\s\S]*?\*\//g, ""), out = [];
  let i = 0;
  const list = (end) => {
    const got = [];
    for (;;) {
      const open = s.indexOf("{", i), semi = s.indexOf(";", i), close = s.indexOf("}", i);
      if (end && close >= 0 && (open < 0 || close < open)) { i = close + 1; return got; }
      if (open < 0) return got;
      if (semi >= 0 && semi < open) { i = semi + 1; continue; } // @import, @charset
      const head = s.slice(i, open).replace(/\s+/g, " ").trim();
      i = open + 1;
      if (/^@(media|supports|container|layer)/.test(head)) { got.push({ head, body: list(true) }); continue; }
      let deep = 1, j = i;
      while (deep && j < s.length) { if (s[j] === "{") deep++; else if (s[j] === "}") deep--; j++; }
      got.push({ head, body: s.slice(i, j - 1).replace(/\s+/g, " ").trim() });
      i = j;
    }
  };
  out.push(...list(false));
  return out;
}

const cut = (head) => { // at commas outside brackets
  const out = [""]; let deep = 0;
  for (const c of head) { if (c === "(" || c === "[") deep++; if (c === ")" || c === "]") deep--; if (c === "," && !deep) out.push(""); else out[out.length - 1] += c; }
  return out.map((x) => x.trim());
};

/** The class names in the texts of sources: whole ones, and beginnings that a value completes (`tone-${x}`, `fl-t${n}`). */
export function classes(sources) {
  const whole = new Set(), begin = new Set();
  const words = (t) => t.split(/[^\w-]+/).filter(Boolean);
  for (const src of sources) {
    for (const m of src.matchAll(/"([^"\n]*)"|'([^'\n]*)'/g)) for (const w of words(m[1] ?? m[2])) whole.add(w);
    for (const m of src.matchAll(/`([^`]*)`/g)) {
      const bits = m[1].split(/\$\{[^}]*\}/);
      bits.forEach((b, i) => {
        for (const w of words(b)) whole.add(w);
        const tail = /[\w-]+$/.exec(b)?.[0];
        if (tail && tail.includes("-") && i < bits.length - 1) begin.add(tail);
      });
    }
  }
  return { whole, begin: [...begin] };
}

/** Whether a selector has classes and all of them are in one of the sources; one without any class is asked of `bare`. */
const needed = ({ whole, begin }, bare) => (sel) => {
  const names = [...sel.replace(/\[[^\]]*\]/g, "").matchAll(/\.(-?[A-Za-z_][\w-]*)/g)].map((m) => m[1]);
  return names.length ? names.every((c) => whole.has(c) || begin.some((b) => c.startsWith(b))) : bare(sel);
};

/** The rules with the selectors `keep` says yes to. */
function kept(list, keep) {
  const out = [];
  for (const r of list) {
    if (Array.isArray(r.body)) { const inside = kept(r.body, keep); if (inside.length) out.push({ head: r.head, body: inside }); continue; }
    if (r.head.startsWith("@")) { if (r.head.startsWith("@keyframes")) out.push(r); continue; } // how paper lies is for the page to say
    const sels = cut(r.head).filter(keep);
    if (sels.length) out.push({ head: sels.join(", "), body: r.body });
  }
  return out;
}

/**
 * The rules whose classes are all used. Rules without any class dress bare
 * elements of a whole page: they stay out, except for `bare`. What several of
 * `others` use comes along: they build on this one, and a rule written in two
 * sheets would undo what stands between.
 */
export function used(list, names, bare = () => false, others = []) {
  const own = needed(names, bare), theirs = others.map((o) => needed(o, () => false));
  return kept(list, (sel) => own(sel) || theirs.filter((f) => f(sel)).length > 1);
}

const text = (list, pad = "") => list.map((r) => (Array.isArray(r.body) ? `${pad}${r.head} {\n${text(r.body, pad + "  ")}\n${pad}}` : `${pad}${r.head} { ${r.body} }`)).join("\n");

/** As text; of the @keyframes only those that are named in it, no @font-face or @page. */
export function write(list) {
  const plain = list.filter((r) => !r.head.startsWith("@") || Array.isArray(r.body)), all = text(plain);
  const frames = list.filter((r) => r.head.startsWith("@keyframes") && new RegExp(`\\b${r.head.slice(10).trim()}\\b`).test(all));
  return text([...frames, ...plain]) + "\n";
}

const flat = (list, at = "") => list.flatMap((r) => (Array.isArray(r.body) ? flat(r.body, r.head) : r.head.startsWith("@") ? [`${at}|${r.head}|${r.body}`] : cut(r.head).map((sel) => `${at}|${sel}|${r.body}`)));
/** list without what another part brings already, selector by selector. */
export function without(list, other) {
  const there = new Set(flat(other));
  const go = (l, at) => l.flatMap((r) => {
    if (Array.isArray(r.body)) { const b = go(r.body, r.head); return b.length ? [{ ...r, body: b }] : []; }
    const left = (r.head.startsWith("@") ? [r.head] : cut(r.head)).filter((sel) => !there.has(`${at}|${sel}|${r.body}`));
    return left.length ? [{ head: left.join(", "), body: r.body }] : [];
  });
  return go(list, "");
}
