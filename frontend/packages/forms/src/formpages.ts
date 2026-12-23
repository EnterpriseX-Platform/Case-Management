// The pages of a form in the builder.
import type { Schema } from "@lowcode/core/types";

/** Puts a page before (-1) or after (1) its neighbour. */
export function movePage(s: Schema, key: string, by: number): Schema {
  const pages = s.pages ?? [], i = pages.findIndex((p) => p.key === key), j = i + by;
  if (i < 0 || j < 0 || j >= pages.length) return s;
  const n = pages.slice();
  [n[i], n[j]] = [n[j], n[i]];
  // fields without a page follow whichever is first: they are tied to it before it moves
  return { ...s, pages: n, fields: s.fields.map((f) => (f.page ? f : { ...f, page: pages[0].key })) };
}
