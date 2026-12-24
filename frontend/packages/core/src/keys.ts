// Keys for things people name in any language. Latin letters and digits are
// kept; a name with none (Thai, for example) gets a neutral key from `base`.
// The result never collides with `taken`, and never looks like an id: what
// stands in an address would be taken for one.
export function slugKey(name: string, base: string, taken: Iterable<string> = [], sep = "-"): string {
  const latin = name.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]+/g, sep).replace(new RegExp(`^${sep}+|${sep}+$`, "g"), "");
  return noId(unique(latin || base, taken, sep), taken, sep);
}
/** An id is a letter and 23 letters or digits; a dash or an underscore makes it a name again. */
const noId = (key: string, taken: Iterable<string>, sep: string) => (/^[a-z][a-z0-9]{23}$/.test(key) ? unique(`${key}${sep}2`, taken, sep) : key);

/** camelCase identifier ("Start date" → startDate), or `base` + number for names without latin letters. */
export function identKey(name: string, base: string, taken: Iterable<string> = []): string {
  const c = name.replace(/[^A-Za-z0-9]+(.)?/g, (_, ch: string | undefined) => (ch ? ch.toUpperCase() : "")).replace(/^[^A-Za-z_]+/, "");
  const id = c ? c.replace(/^./, (x) => x.toLowerCase()) : "";
  return noId(unique(id || base, taken, ""), taken, "_"); // a list has such a key, and an address
}

/**
 * Words a field may not be called inside: conditions read them as something
 * else (a function of the expression language, or a value the system keeps).
 */
const WORDS = new Set(`all none any one filter map find findIndex findLast findLastIndex count sum groupBy sortBy reduce len type abs log2 ceil
 floor round int float string trim trimPrefix trimSuffix upper lower split splitAfter replace repeat join indexOf lastIndexOf hasPrefix hasSuffix
 max min mean median toJSON fromJSON toBase64 fromBase64 now duration date timezone first last get take keys values toPairs fromPairs merge
 reverse uniq concat flatten sort bitnot bitand bitor bitxor bitnand bitshl bitshr bitushr addDays daysBetween monthsBetween
 and or not in contains matches startsWith endsWith let if else true false nil
 caseNumber number initiator fiscalYear loopCounter lastChild lastChildStatus item`.split(/\s+/));
export const reserved = (key: string) => WORDS.has(key) || key.startsWith("__");

// Thai written with Latin letters, near enough to recognise the word again.
const CONSONANTS: Record<string, string> = { ก: "k", ข: "kh", ฃ: "kh", ค: "kh", ฅ: "kh", ฆ: "kh", ง: "ng", จ: "ch", ฉ: "ch", ช: "ch", ซ: "s", ฌ: "ch", ญ: "y", ฎ: "d", ฏ: "t",
  ฐ: "th", ฑ: "th", ฒ: "th", ณ: "n", ด: "d", ต: "t", ถ: "th", ท: "th", ธ: "th", น: "n", บ: "b", ป: "p", ผ: "ph", ฝ: "f", พ: "ph", ฟ: "f", ภ: "ph", ม: "m", ย: "y", ร: "r",
  ฤ: "rue", ล: "l", ฦ: "lue", ว: "w", ศ: "s", ษ: "s", ส: "s", ห: "h", ฬ: "l", อ: "o", ฮ: "h" };
const VOWELS: Record<string, string> = { "ะ": "a", "ั": "a", "า": "a", "ำ": "am", "ิ": "i", "ี": "i", "ึ": "ue", "ื": "ue", "ุ": "u", "ู": "u", "เ": "e", "แ": "ae", "โ": "o", "ใ": "ai", "ไ": "ai" };
export function latin(s: string): string {
  return s.replace(/[\u0e00-\u0e7f]+/g, (w) => w
    .replace(/[\u0e48-\u0e4b\u0e47\u0e4d\u0e4e]/g, "") // tones say nothing here, and stand between a letter and its silencer
    .replace(/[ก-ฮ][ิุ]?\u0e4c/g, "").replace(/รร(?=[ก-ฮ])/g, "ั").replace(/รร/g, "ัน")
    .replace(/([เแโใไ])([ก-ฮ])/g, "$2$1") // written before the letter, said after it
    .replace(/อ(?=[ะัาำิีึืุูเแโใไ])/g, "")
    .replace(/[๐-๙]/g, (d) => String(d.charCodeAt(0) - 0xe50))
    .replace(/[\u0e00-\u0e7f]/g, (c) => CONSONANTS[c] ?? VOWELS[c] ?? " "));
}

/** The inner name of a field from its label, in any language: "Start date" → startDate, "วงเงินรวม" → wngengoenrwm. */
export function fieldKey(label: string, base: string, taken: Iterable<string> = []): string {
  const words = latin(label).normalize("NFKD").replace(/[\u0300-\u036f]/g, "").replace(/^[^A-Za-z]+/, "").split(/[^A-Za-z0-9]+/).filter(Boolean);
  let k = "";
  for (const w of words) { if (k && k.length + w.length > 32) break; k += k ? w[0].toUpperCase() + w.slice(1) : w[0].toLowerCase() + w.slice(1); }
  k = k.slice(0, 32) || base;
  const used = new Set(taken);
  if (!reserved(k) && !used.has(k)) return k;
  let n = 2;
  while (used.has(`${k}${n}`) || reserved(`${k}${n}`)) n++;
  return `${k}${n}`;
}
/** Whether a key is still what its label gave it (with a number, when that was taken). */
export const fromLabel = (key: string, label: string, base = "field") => { const b = fieldKey(label, base).replace(/\d+$/, ""); return key.replace(/\d+$/, "") === b; };

function unique(base: string, taken: Iterable<string>, sep: string): string {
  const ks = new Set(taken);
  if (!ks.has(base)) return base;
  let n = 2;
  while (ks.has(`${base}${sep}${n}`)) n++;
  return `${base}${sep}${n}`;
}
