// Labels in two languages: a plain string is Thai (or the only one there is).
import { currentLang } from "./i18n.ts";

export type Text = string | { th?: string; en?: string };

/** A label in the language of the screen, or the one there is. */
export const tx = (x?: Text): string => (!x ? "" : typeof x === "string" ? x : (currentLang() === "th" ? x.th || x.en : x.en || x.th) ?? "");
/** One language of a label. */
export const part = (x: Text | undefined, l: "th" | "en"): string => (!x ? "" : typeof x === "string" ? (l === "th" ? x : "") : x[l] ?? "");
export const withPart = (x: Text | undefined, l: "th" | "en", v: string): Text => {
  const n = { th: part(x, "th"), en: part(x, "en"), [l]: v };
  return n.en ? n : n.th;
};
