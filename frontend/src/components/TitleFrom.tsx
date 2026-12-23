"use client";
// Which answer gives a new case its title, so that nobody writes the name of
// the project twice and a list tells cases apart. Part of the version.
import { useState } from "react";
import { api, AskedField } from "@/lib/api";
import { t } from "@/lib/i18n";
import { said } from "@lowcode/core/said";
import Dropdown from "@lowcode/ui/Dropdown";
import { Err, Field } from "@/components/ui";

const NAMES = ["text", "textarea", "longtext", "select", "radio", "enum", "org"];

export default function TitleFrom({ vid, value, fields, disabled, onSaved }: { vid: string; value?: string; fields: AskedField[]; disabled?: boolean; onSaved: () => void }) {
  const [e, setE] = useState<string>(), [ok, setOk] = useState(false);
  // everybody who sees the case reads its title: protected answers are not offered
  const may = fields.filter((f) => NAMES.includes(f.type) && !f.mask && !f.personal && !f.hiddenFor?.length).sort((a, b) => Number(!!b.start) - Number(!!a.start));
  const put = (field: string) => { setOk(false); setE(undefined); api.put(`/api/versions/${vid}/title`, { field }).then(() => { setOk(true); onSaved(); }).catch((x) => setE(said(x))); };
  return <section className="card">
    <div className="st-h"><h2>{t("Title of a case")}</h2>{ok && <span className="small th-ok" role="status">{t("Saved")}</span>}</div>
    <p className="muted small">{t("Choose the question whose answer names the case. Whoever opens one is then not asked for a title before the form.")}</p>
    <Err e={e} />
    <Field label={t("The title comes from")}><Dropdown disabled={disabled} value={value || "-"} fmt={(k) => fields.find((f) => f.key === k)?.label ?? k} onChange={(x) => x && put(x === "-" ? "" : x)}
      options={[{ value: "-", label: t("Whoever opens the case writes it") }, ...may.map((f) => ({ value: f.key, label: f.label || f.key }))]} /></Field>
  </section>;
}
