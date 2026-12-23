// Several values written in one box, separated by commas: how the text is
// read, how the values are shown, and which pieces cannot be used.
export type Many<T> = { read: (text: string) => T; show: (v: T) => string; bad: (text: string) => string[] };

const pieces = (text: string) => text.split(",").map((x) => x.trim()).filter(Boolean);
const isPair = (x: string) => x.indexOf("=") > 0; // a name, then =
const none = () => [];

/** a, b */
export const LIST: Many<string[]> = { read: pieces, show: (v) => v.join(", "), bad: none };
/** new=old, kept as text */
export const PAIR_LIST: Many<string[]> = { read: (s) => pieces(s).filter(isPair), show: LIST.show, bad: (s) => pieces(s).filter((x) => !isPair(x)) };
/** label=value */
export const PAIRS: Many<Record<string, string>> = {
  read: (s) => Object.fromEntries(PAIR_LIST.read(s).map((x) => { const i = x.indexOf("="); return [x.slice(0, i).trim(), x.slice(i + 1).trim()]; })),
  show: (v) => Object.entries(v).map(([k, x]) => `${k}=${x}`).join(", "),
  bad: PAIR_LIST.bad,
};

/** What the box shows: what was typed as long as it still means the values, otherwise the values. */
export const shown = <T,>(kind: Many<T>, value: T, typed?: string) => (typed !== undefined && kind.show(kind.read(typed)) === kind.show(value) ? typed : kind.show(value));
