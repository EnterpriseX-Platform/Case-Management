// The page that names the roles of the organisation: what keeps it from being
// saved, and the code of a role that is made there.

/** What stands in the way of saving the names. */
export function badRoleNames(rows: { key: string; th: string; en: string }[]): string | undefined {
  const by = new Map<string, string>(), keys = new Set<string>();
  for (const r of rows) {
    if (keys.has(r.key)) return "This code is there twice";
    keys.add(r.key);
    for (const n of [r.th, r.en].map((x) => x.trim().toLowerCase()).filter(Boolean)) {
      if (by.has(n) && by.get(n) !== r.key) return "Two roles have the same name. People could not tell them apart.";
      by.set(n, r.key);
    }
  }
}
/** A code for a role that is made here: from its English name, else a number not yet used. */
export function newRoleKey(en: string, used: string[]): string {
  const base = en.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40) || "role";
  for (let i = base === "role" ? 1 : 0; ; i++) { const k = i ? `${base}-${i}` : base; if (!used.includes(k)) return k; }
}
