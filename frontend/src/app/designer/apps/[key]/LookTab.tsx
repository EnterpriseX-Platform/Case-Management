"use client";
// The look of the app: only what differs from the organisation's.
import { useState } from "react";
import { t } from "@/lib/i18n";
import { tx } from "@/lib/app";
import { useTheme } from "@/lib/theme";
import { ThemeForm } from "@/components/ThemeForm";
import { Err } from "@/components/ui";
import type { Shared } from "./page";

export function LookTab({ c, edit, readOnly }: Shared) {
  const { now: _, ...org } = useTheme();
  const [e, setE] = useState<string>();
  const own = Object.keys(c.theme ?? {}).length > 0;
  return <fieldset className="plain" disabled={readOnly}>
    <Err e={e} />
    <ThemeForm d={c.theme ?? {}} base={org} name={tx(c.name)} onError={setE} onChange={(x) => edit((n) => ({ ...n, theme: Object.keys(x).length ? x : undefined }))}>
      <div className="mt">{own ? <button className="btn-s" onClick={() => edit((n) => ({ ...n, theme: undefined }))}>{t("Same as the organisation")}</button>
        : <span className="small muted">{t("The app looks like the organisation until something is changed here.")}</span>}</div>
    </ThemeForm>
  </fieldset>;
}
