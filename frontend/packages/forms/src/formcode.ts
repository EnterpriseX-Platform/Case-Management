// The form as code for another React application: it draws with the same parts
// as here, so rules, pages, tables and formulas work there as they do here.
import type { Form } from "@lowcode/core/types";

/** A name React takes for a component, out of the name of the form. */
export function componentName(form: Pick<Form, "name" | "key">) {
  const words = (s: string) => s.replace(/[^A-Za-z0-9]+/g, " ").trim().split(" ").filter(Boolean).map((w) => w[0].toUpperCase() + w.slice(1)).join("").replace(/^\d+/, "");
  return words(form.name ?? "") || words(form.key) || "GeneratedForm";
}

const lines = (xs: unknown[]) => `[\n${xs.map((x) => `  ${JSON.stringify(x)},`).join("\n")}\n]`;

export function toTSX(form: Form) {
  const { fields, pages, layout } = form.schema, name = componentName(form);
  return `// ${(form.name || form.key).replace(/\s+/g, " ")}: made with the form builder (key: ${form.key})
"use client";
import { useState } from "react";
import FormRenderer, { validate } from "./FormRenderer";
import type { Field${pages?.length ? ", FormPage" : ""} } from "@lowcode/core/types";
import "@lowcode/forms/style.css";

const fields: Field[] = ${lines(fields)};
${pages?.length ? `const pages: FormPage[] = ${lines(pages)};\n` : ""}
export default function ${name}({ value = {}, onSubmit }: { value?: Record<string, any>; onSubmit: (data: Record<string, any>) => void }) {
  const [data, setData] = useState(value), [errors, setErrors] = useState<Record<string, string>>({});
  return (
    <form noValidate onSubmit={(e) => { e.preventDefault(); const bad = validate(fields, data${pages?.length ? ", pages" : ""}); setErrors(bad); if (!Object.keys(bad).length) onSubmit(data); }}>
      <FormRenderer fields={fields}${pages?.length ? " pages={pages}" : ""}${layout ? ` layout="${layout}"` : ""} data={data} onChange={setData} errors={errors} />
      <button className="btn" type="submit">ส่ง</button>
    </form>
  );
}
`;
}
