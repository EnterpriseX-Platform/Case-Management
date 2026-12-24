"use client";
// Inline "create" card for list pages: only the name is asked for, the key is
// made from it and can be changed under "Technical name".
import { useState } from "react";
import Technical, { wrongKey } from "@/app/Technical";
import { t } from "@/lib/i18n";
import { Field } from "./ui";
import { slugKey } from "@lowcode/core/keys";

const slug = (s: string) => s.toLowerCase().normalize("NFKD").replace(/[^a-z0-9]+/g, "-").replace(/^-/, "");

export default function NewItem({ onCreate, onCancel, label, taken = [] }: { /** keys that are there already */ taken?: string[]; onCreate: (key: string, name: string) => void; onCancel: () => void; label: string }) {
  const [name, setName] = useState("");
  const [typed, setTyped] = useState<string>();
  const [rnd] = useState(() => Math.random().toString(36).slice(2, 6));
  const k = typed ?? (name.trim() ? slugKey(name, `item-${rnd}`, taken) : ""), key = k.replace(/-$/, ""); // a "-" at the end is one still typing
  return (
    <section className="card" style={{ marginBottom: 16 }}>
      <h3>{label}</h3>
      <Field label={t("Name")}><input autoFocus value={name} onChange={(e) => setName(e.target.value)} /></Field>
      <Technical value={k} taken={taken} onChange={(x) => setTyped(slug(x))} />
      <div className="bar"><button className="btn" disabled={!name.trim() || !key || !!wrongKey(key, taken)} onClick={() => onCreate(key, name)}>{t("Create")}</button><button className="link" onClick={onCancel}>{t("Cancel")}</button></div>
    </section>
  );
}
