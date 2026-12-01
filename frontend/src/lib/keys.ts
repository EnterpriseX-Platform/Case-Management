// Keys for things people name in any language. Latin letters and digits are
// kept; a name with none (Thai, for example) gets a neutral key from `base`.
// The result never collides with `taken`.
export function slugKey(name: string, base: string, taken: Iterable<string> = [], sep = "-"): string {
  const latin = name.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]+/g, sep).replace(new RegExp(`^${sep}+|${sep}+$`, "g"), "");
  return unique(latin || base, taken, sep);
}

/** camelCase identifier ("Start date" → startDate), or `base` + number for names without latin letters. */
export function identKey(name: string, base: string, taken: Iterable<string> = []): string {
  const c = name.replace(/[^A-Za-z0-9]+(.)?/g, (_, ch: string | undefined) => (ch ? ch.toUpperCase() : "")).replace(/^[^A-Za-z_]+/, "");
  const id = c ? c.replace(/^./, (x) => x.toLowerCase()) : "";
  return unique(id || base, taken, "");
}

function unique(base: string, taken: Iterable<string>, sep: string): string {
  const ks = new Set(taken);
  if (!ks.has(base)) return base;
  let n = 2;
  while (ks.has(`${base}${sep}${n}`)) n++;
  return `${base}${sep}${n}`;
}
