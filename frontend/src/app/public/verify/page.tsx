"use client";
// Is this letter real? The code stands behind the # of the address, so it
// is not sent anywhere but in the question itself.
import { useEffect, useState } from "react";
import { Err, Field, Page } from "@/components/ui";
import { api } from "@/lib/api";
import { date } from "@lowcode/core/format";
import { t } from "@/lib/i18n";
import { LetterCheck, spaced } from "@/lib/letters";

export default function Verify() {
  const [code, setCode] = useState("");
  const [x, setX] = useState<LetterCheck>();
  const [e, setE] = useState<string>();
  const [busy, setBusy] = useState(false);
  const ask = (c: string) => {
    setBusy(true); setE(undefined); setX(undefined);
    api.post<LetterCheck>("/api/public/letter", { code: c }).then(setX).catch((y) => setE(y.status === 404 ? t("No letter has this code. It was not issued here, or the code is wrong.") : y.status === 429 ? t("Too many tries. Wait a few minutes.") : y.message)).finally(() => setBusy(false));
  };
  useEffect(() => { const c = decodeURIComponent(location.hash.slice(1)); if (c) { setCode(spaced(c)); ask(c); } }, []); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <Page title={t("Check a letter")} crumb={{ href: "/public", label: t("Online services") }}>
      <section className="card narrow pu-t">
        <Err e={e} />
        {x && <div className={x.ended ? "err" : "ok"} role="status"><b>{t(x.ended ? "Withdrawn: this letter does not count any more" : "This letter is real and counts")}</b></div>}
        {x && <><dl className="kv"><dt>{t("Letter")}</dt><dd>{x.name}</dd><dt>{t("Number of the letter")}</dt><dd>{x.no}</dd><dt>{t("Issued by")}</dt><dd>{x.office}</dd><dt>{t("Issued on")}</dt><dd>{date(x.at)}</dd>
          {x.ended && <><dt>{t("Withdrawn on")}</dt><dd>{date(x.ended)}</dd></>}{x.shows.map((s) => <div key={s.key ?? s.label} style={{ display: "contents" }}><dt>{s.label}</dt><dd style={{ whiteSpace: "pre-line" }}>{s.value}</dd></div>)}</dl>
          <p className="small muted">{t("Compare this with the paper. If anything differs, the paper was changed.")}</p></>}
        <form onSubmit={(y) => { y.preventDefault(); ask(code); }}>
          <Field label={t("Code on the letter")}><input className="mono" autoComplete="off" spellCheck={false} value={code} onChange={(y) => setCode(y.target.value.toUpperCase())} /></Field>
          <button className={x ? "btn-o" : "btn"} disabled={busy || !code.trim()}>{t("Check")}</button></form>
      </section>
    </Page>
  );
}
