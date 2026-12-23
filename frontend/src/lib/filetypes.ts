// Kinds of files by what people call them, for the rules of the organisation.
import { FILE_KINDS } from "@lowcode/forms/filekinds";

export const clean = (l: string[]) => Array.from(new Set(l.map((x) => x.trim().replace(/^\./, "").toLowerCase()).filter(Boolean)));
const known = (x: string) => FILE_KINDS.some((g) => g.types.includes(x));

/** One entry per kind: whether it is accepted, and whether only some of its endings are. */
export const kindsOf = (types: string[]) => FILE_KINDS.map((g) => { const has = g.types.filter((x) => types.includes(x)); return { ...g, on: has.length > 0, part: has.length > 0 && has.length < g.types.length, has }; });
/** A kind switched on takes all of its endings, switched off none. */
export const switched = (types: string[], kind: string, on: boolean): string[] => {
  const own = FILE_KINDS.find((g) => g.value === kind)?.types ?? [];
  return on ? clean([...types, ...own]) : types.filter((x) => !own.includes(x));
};
/** What belongs to no kind, as text to change. */
export const others = (types: string[]) => types.filter((x) => !known(x)).join(", ");
export const withOthers = (types: string[], text: string) => clean([...types.filter(known), ...text.split(/[\s,]+/)]);
