import { said } from "@lowcode/core/said";
import { currentLang, t } from "./i18n.ts";
import { REFUSALS } from "./refusals.ts";

// What the server answers, in the language of the page. Pages need not do
// anything: every ApiError already carries the words (lib/api.ts). say() is
// for the messages that come inside an answer, such as the lines of an import.

/** Words of the page itself: Thai, perhaps with an English name in it, but no English sentence. */
const own = (s: string) => /[ก-๙]/.test(s) && !/\b[a-z]{2,}(,? [a-z]{2,}){2,}|[:;] [a-z]{2,}/.test(s);
const KIND = /^(conflict|forbidden|invalid request|engine|not found): /;
/** Where a version or a request stands, as the server writes it in a sentence. */
const STATES: Record<string, string> = { draft: "ร่าง", review: "ฉบับที่รอตรวจ", approved: "ฉบับที่อนุมัติ", published: "ฉบับที่เผยแพร่", archived: "ฉบับที่เลิกใช้", retired: "ฉบับที่เลิกใช้", rejected: "ฉบับที่ไม่อนุมัติ", completed: "เสร็จแล้ว", cancelled: "ยกเลิกแล้ว", active: "กำลังดำเนินการ", closed: "ปิดแล้ว", pending: "รออยู่" };

const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
let shapes: { re: RegExp; to: string }[] | undefined;
// a name at the beginning could swallow "line 4: the activity", so those come last
const weight = (k: string) => k.replaceAll("{}", "").length - (/^\{\}(?!:)/.test(k) ? 1000 : 0);
// the longest first, so that "stage {}: unknown colour {}" comes before "stage {}: {}"
const all = () => shapes ??= Object.keys(REFUSALS).filter((k) => k.includes("{}")).sort((a, b) => weight(b) - weight(a))
  .map((k) => ({ re: new RegExp("^" + k.split("{}").map(esc).join("(.+?)") + "$", "s"), to: REFUSALS[k] }));

/** The Thai of one message, undefined when nobody has written it. */
function thai(m: string, depth = 0): string | undefined {
  m = m.trim();
  while (KIND.test(m)) m = m.replace(KIND, "");
  if (own(m)) return m;
  if (t(m) !== m) return t(m);
  if (REFUSALS[m]) return REFUSALS[m];
  // the parts know the words of forms, flows and lists better
  if (!depth) { const p = said(m); if (p !== m && own(p)) return p; }
  for (const { re, to } of all()) {
    const x = re.exec(m);
    if (!x || (to.startsWith("{}") && !/^[^:]*$/.test(x[1]) && sentence(x[1].slice(x[1].indexOf(":") + 1)))) continue;
    let n = 0;
    const part = (s: string) => {
      const v = s.replace(/^"(.*)"$/s, "$1").replaceAll('\\"', '"');
      return STATES[v] ?? (depth < 3 ? thai(v, depth + 1) : undefined) ?? v;
    };
    // a sentence inside this one that nobody has written makes the whole not Thai
    if (x.slice(1).some((s) => depth < 3 && sentence(s) && !thai(s, depth + 1))) continue;
    return to.replace(/\{(\d?)\}/g, (_, i) => part(x[i ? Number(i) : ++n] ?? ""));
  }
  if (m.includes("; ")) {
    const xs = m.split("; ").map((x) => thai(x, depth));
    return xs.every(Boolean) ? xs.join("; ") : undefined;
  }
  // "Name of the field: what is wrong with it"; the name stays as people wrote it
  const i = m.indexOf(": ");
  if (i > 0) { const rest = thai(m.slice(i + 2), depth); if (rest) return `${t(m.slice(0, i))}: ${rest}`; }
  return undefined;
}
/** English in a sentence, and not a name, a file or a number. */
const sentence = (s: string) => !own(s) && s.replace(/^"|"$/g, "").trim().split(/\s+/).filter((w) => /^[a-z]{2,}[,.:;]?$/.test(w)).length > 2;

/** What can always be said, by the kind of answer. */
export function general(status = 0): string {
  return t(status === 401 ? "Sign in again to go on."
    : status === 403 ? "You do not have the right to do this. Ask an administrator if you need it."
    : status === 404 ? "This is not here any more, or you may not see it."
    : status === 409 ? "Something changed in the meantime. Load the page again and try once more."
    : status === 413 ? "The file is too large."
    : status === 429 ? "Too many tries. Wait a few minutes."
    : status >= 500 || !status ? "The system cannot answer just now. Try again in a moment; if it stays like this, tell an administrator."
    : "Something in it is wrong or missing. Check it and try again.");
}

const BARE = /^(error|forbidden|not found|conflict|invalid request|unauthorized|internal server error|bad gateway|service unavailable|gateway timeout|failed to fetch|load failed)$/i;

/** An answer in the language of the page; what has no words in it becomes the general sentence, never the raw text. */
export function explain(m: string, status = 0): string {
  const raw = m.trim();
  if (!raw || BARE.test(raw) || status >= 500) return raw && status < 500 && t(raw) !== raw ? t(raw) : general(status);
  if (currentLang() === "th") return thai(raw) ?? general(status);
  let x = raw;
  while (KIND.test(x)) x = x.replace(KIND, "");
  return x.charAt(0).toUpperCase() + x.slice(1);
}

/** A message that came inside an answer. */
export const say = (m: string) => (m ? explain(m, 400) : "");

/** Why a step stopped, for who puts it right: what nobody has written in Thai stays as the other system said it. */
export const why = (m: string) => (currentLang() === "th" && thai(m)) || m;
