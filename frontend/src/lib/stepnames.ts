// The steps of a flow by name, read from its file: for pages that know a step
// only by its inner key.
const plain = (s: string) => s.replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(+n)).replace(/&#x([\da-f]+);/gi, (_, n) => String.fromCodePoint(parseInt(n, 16)))
  .replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ").trim();

export type StepOf = { id: string; name: string };
/** Everything a case can stand at: tasks, events, parts of a flow; the order of the file. */
export function stepsOf(bpmn?: string): StepOf[] {
  const out: StepOf[] = [];
  for (const [, tag, attrs] of (bpmn ?? "").matchAll(/<(?:[\w-]+:)?(\w+)((?:\s+[\w:.-]+\s*=\s*(?:"[^"]*"|'[^']*'))*)\s*\/?>/g)) {
    if (!/(task|event|subprocess|callactivity)$/i.test(tag)) continue;
    const at = (k: string) => new RegExp(`\\s${k}\\s*=\\s*(?:"([^"]*)"|'([^']*)')`).exec(attrs);
    const id = at("id"), name = at("name");
    if (id) out.push({ id: id[1] ?? id[2], name: plain(name?.[1] ?? name?.[2] ?? "") });
  }
  return out;
}
/** The name of a step in the first of the lists that knows one. */
export const stepName = (id: string, ...lists: StepOf[][]) => { for (const l of lists) { const x = l.find((s) => s.id === id); if (x?.name) return x.name; } return ""; };
