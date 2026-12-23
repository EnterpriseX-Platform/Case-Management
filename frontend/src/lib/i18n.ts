// The language of the user interface. Screens write their text in English inside
// t(); the Thai text stands in th.ts. The choice is kept in a cookie so every
// page of this address follows it; without one the browser's language decides.
import { TH } from "./th.ts";

export type Lang = "th" | "en";
let lang: Lang | undefined;

export function currentLang(): Lang {
  if (lang) return lang;
  if (typeof document === "undefined") return "en";
  const m = /(?:^|; )cm_lang=(th|en)/.exec(document.cookie);
  lang = m ? (m[1] as Lang) : navigator.language.toLowerCase().startsWith("th") ? "th" : "en";
  return lang;
}

export function setLang(l: Lang) {
  document.cookie = `cm_lang=${l}; Path=/; Max-Age=31536000; SameSite=Lax`;
  location.reload();
}

export function t(s: string): string {
  return currentLang() === "th" ? (TH[s] ?? s) : s;
}

/** For dates and numbers: Thai dates come with the Buddhist year. */
export const locale = () => (currentLang() === "th" ? "th-TH" : "en-GB");
/** A fiscal year as people of the language write it (2027 is 2570). */
export const fiscal = (y?: number | string) => (y ? String(currentLang() === "th" ? Number(y) + 543 : y) : "-");
