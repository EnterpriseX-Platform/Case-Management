// What an app is known by beside its name: its logo, a drawing its builder
// chose, or else the first letters of its name, on its main colour.
import Icon from "@lowcode/ui/Icon";

const lead = (w?: string) => (w ? Array.from(w).find((c) => /[\p{L}\p{N}]/u.test(c) && !/[เแโใไ]/.test(c)) ?? "" : "");
/** One or two letters that stand for a name; a vowel written in front of a Thai word is passed over. */
export const initials = (name = "") => { const w = name.split(/[\s._()-]+/).filter(Boolean); return (lead(w[0]) + (w.length > 1 ? lead(w[1]) : "")).toUpperCase() || "?"; };

export default function AppSign({ name, logo, sign, size = 28 }: { name: string; logo?: string; sign?: string; size?: number }) {
  if (logo) return <img className="hdr-logo" src={logo} alt="" />;
  return <span className="ap-sign" style={{ width: size, height: size, fontSize: Math.round(size * 0.46) }} aria-hidden>{sign ? <Icon name={sign} size={Math.round(size * 0.64)} /> : initials(name)}</span>;
}
