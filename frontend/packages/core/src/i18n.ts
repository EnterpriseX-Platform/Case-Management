// The language of the parts. Screens write their text in English inside t();
// the words of another language are added by whoever has them. The choice is
// kept in a cookie so every page of this address follows it; without one the
// browser's language decides.
export type Lang = "th" | "en";
let lang: Lang | undefined;
const words: Record<string, string> = {};

/** Thai words by their English ones; those that are there already stay unless over is set. */
export function addWords(w: Record<string, string>, over = true) { for (const k in w) if (over || !(k in words)) words[k] = w[k]; }

export function currentLang(): Lang {
  if (lang) return lang;
  if (typeof document === "undefined") return "en";
  const m = /(?:^|; )cm_lang=(th|en)/.exec(document.cookie);
  lang = m ? (m[1] as Lang) : navigator.language.toLowerCase().startsWith("th") ? "th" : "en";
  return lang;
}

/** For a system that keeps the language itself. */
export function setLanguage(l: Lang) { lang = l; }

export function setLang(l: Lang) {
  document.cookie = `cm_lang=${l}; Path=/; Max-Age=31536000; SameSite=Lax`;
  location.reload();
}

export function t(s: string): string {
  return currentLang() === "th" ? (words[s] ?? s) : s;
}

/** For dates and numbers: Thai dates come with the Buddhist year. */
export const locale = () => (currentLang() === "th" ? "th-TH" : "en-GB");
/** A fiscal year as people of the language write it (2027 is 2570). */
export const fiscal = (y?: number | string) => (y ? String(currentLang() === "th" ? Number(y) + 543 : y) : "-");
