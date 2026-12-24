"use client";
// What a new thing is called inside definitions: made from its name, open to
// change until it is there, and nothing one has to think about.
import { isId } from "@/lib/href";
import { t } from "@/lib/i18n";
import { say } from "@/lib/say";

/** What is wrong with a name for a new thing. Some are saved with a PUT, which
 *  answers 404 for the look of an id and writes over what is there already. */
export const wrongKey = (key: string, taken: string[]): string | undefined =>
  isId(key) ? say(`the key ${key} looks like an id: choose a readable one`) : taken.includes(key) ? say(`${key} is there already`) : undefined;

export default function Technical({ value, taken, onChange }: { value: string; taken: string[]; onChange: (key: string) => void }) {
  const wrong = wrongKey(value, taken);
  return <details className="bp-show"><summary>{t("Technical name")}</summary>
    <input className="mono" aria-label={t("Technical name")} aria-invalid={wrong ? true : undefined} value={value} onChange={(x) => onChange(x.target.value.trim())} />
    {wrong && <span className="ferr" role="alert">{wrong}</span>}</details>;
}
