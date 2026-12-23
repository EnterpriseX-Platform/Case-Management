// The eight colours of stages and choices. Kept as "1".."8"; the tokens
// --fl-N (ground), --fl-N-ink (text on it) and --fl-N-mark (a dot or a line)
// are in flow.css for light and dark, checked for contrast by a test.
import { currentLang } from "./i18n.ts";

export const TONES: { value: string; label: string }[] = [
  { value: "1", label: "Blue" }, { value: "2", label: "Teal" }, { value: "3", label: "Green" }, { value: "4", label: "Yellow" },
  { value: "5", label: "Orange" }, { value: "6", label: "Red" }, { value: "7", label: "Purple" }, { value: "8", label: "Grey" },
];
/** The class that sets the colours; anything else than "1".."8" is no colour. */
export const tone = (c?: string) => (c && /^[1-8]$/.test(c) ? `fl-t fl-t${c}` : "");

type Opts = { options?: { value: string; label: string; color?: string }[] };
/** The choices of a value one by one, when one of them has a colour. */
export function toned(v: unknown, f?: Opts): { label: string; color?: string }[] | undefined {
  if (!f?.options?.some((o) => tone(o.color)) || v === undefined || v === null || v === "") return undefined;
  return (Array.isArray(v) ? v : [v]).map((x) => { const o = f.options!.find((y) => y.value === String(x)); return { label: o?.label ?? String(x), color: o?.color }; });
}
/** The name of a stage in the language of the screen. */
export const stageLabel = (s: { name: string; nameEn?: string }) => (currentLang() === "en" && s.nameEn ? s.nameEn : s.name);
