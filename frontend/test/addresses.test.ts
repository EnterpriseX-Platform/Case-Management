// Whoever leaves a page without <Link> or the router puts tenant and ids in by
// itself: an address made by hand would go on saying names.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

const PLACE = /\/(?:a|site|p|s|studio|designer|public\/s|public\/data|admin\/lists|dashboards)\/|\/(?:cases\/new|admin\/rounds|admin\/clock|ops\/cases|admin\/audit)\?/;
const SINK = /<a\s(?:[^<]*?\s)?href=|location\.href\s*=(?!=)|location\.(?:assign|replace)\(|(?:push|replace)State\(|window\.open\(/g;

/** What stands in the bracket that opens at i, with it; else up to the end of the text or line. */
function piece(s: string, i: number): string {
  const q = s[i];
  if (q === '"') return s.slice(i, s.indexOf('"', i + 1) + 1);
  if (!"({".includes(q)) return s.slice(i).split(/[;\n]/, 1)[0];
  let deep = 0;
  for (let n = i; n < s.length; n++) {
    if ("({".includes(s[n])) deep++;
    else if (")}".includes(s[n]) && --deep === 0) return s.slice(i, n + 1);
  }
  return s.slice(i);
}
/** The places in the addresses of a source that go through none of the functions. */
function bare(source: string): string[] {
  return [...source.matchAll(SINK)].flatMap((m) => {
    const end = m.index + m[0].length;
    let x = piece(source, m[0].endsWith("(") ? end - 1 : end);
    for (let f: RegExpExecArray | null; (f = /\b(?:tp|withTenant|toIds)(?=\()/.exec(x));) x = x.slice(0, f.index) + x.slice(f.index + f[0].length + piece(x, f.index + f[0].length).length);
    return PLACE.test(x) && !x.includes("/api/") ? [x] : [];
  });
}

test("an address made by hand is seen, one that goes through the functions is not", () => {
  for (const x of ['<a className="x" href={`/${t}/a/${k}/home`}>', '<a href="/designer/forms/x">', "location.assign(ok ? tp(a) : `/designer/apps/${k}`);", 'location.href = "/studio/x/1";', 'window.open(`/${t}/cases/new?type=${k}`, "_blank");', 'history.replaceState(null, "", `/dashboards/${id}`);'])
    assert.equal(bare(x).length, 1, x);
  for (const x of ["<a href={withTenant(`/a/${k}/home`)}>", "location.assign(tp(`/designer/apps/${f(k)}`));", '<Link href={`/a/${k}`}>', '<a href={own ? "/staff" : withTenant(`/a/${e(k)}/home`)}>', "<a href={`/${t}/home`}>", 'history.replaceState(null, "", `?tab=${k}`);'])
    assert.equal(bare(x).length, 0, x);
});

test("no page and no part makes the address of a thing by hand", () => {
  const root = new URL("../", import.meta.url), found: string[] = [];
  // another organisation than that of the page: the server says the ids
  const known = ["src/app/platform/page.tsx", "src/components/runtime/AppReleases.tsx"];
  for (const dir of ["src", "packages"]) for (const f of readdirSync(new URL(dir, root), { recursive: true, encoding: "utf8" })) {
    const path = `${dir}/${f}`;
    if (!/\.tsx?$/.test(f) || f.includes("node_modules") || known.includes(path)) continue;
    // a folder may be called [key]: as a path, not as part of an address
    for (const x of bare(readFileSync(new URL(path.split("/").map(encodeURIComponent).join("/"), root), "utf8"))) found.push(`${path}: ${x.slice(0, 120)}`);
  }
  assert.deepEqual(found, []);
});
