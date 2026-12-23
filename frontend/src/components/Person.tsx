"use client";
// A person in a list or a history: the first letter of the name in a round
// field, coloured by the name so that one finds somebody again.
import Icon from "@lowcode/ui/Icon";

// Thai vowels that are written before their consonant are no first letter
const first = (name: string) => [...name.trim()].find((x) => !/[\u0e31\u0e34-\u0e3a\u0e40-\u0e4e\s"'(.]/.test(x))?.toUpperCase() ?? "";
const tint = (name: string) => ([...name].reduce((n, x) => (n * 31 + x.codePointAt(0)!) % 997, 7) % 5) + 1;

export default function Face({ name, size = 32, icon }: { name?: string; size?: number; /** nobody in particular: a picture instead of a letter */ icon?: string }) {
  return <span className={"face" + (name ? ` face-${tint(name)}` : "")} style={{ width: size, height: size, fontSize: Math.round(size * .44) }} aria-hidden>
    {name ? first(name) : <Icon name={icon ?? "people"} size={Math.round(size * .6)} />}</span>;
}
