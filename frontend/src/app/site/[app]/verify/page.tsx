"use client";
// Is this letter real? The code stands behind the # of the address, so it is
// not sent anywhere but in the question itself.
import { useEffect, useState } from "react";
import { SitePage } from "@/components/site/parts";
import { Err } from "@/components/ui";
import { api } from "@/lib/api";
import { t } from "@/lib/i18n";
import { LetterCheck, spaced } from "@/lib/letters";
import { date } from "@lowcode/core/format";
import Icon from "@lowcode/ui/Icon";

export default function Verify() {
  const [code, setCode] = useState(""), [x, setX] = useState<LetterCheck>(), [e, setE] = useState<string>(), [busy, setBusy] = useState(false);
  const ask = (c: string) => { setBusy(true); setE(undefined); setX(undefined);
    api.post<LetterCheck>("/api/public/letter", { code: c }).then(setX).catch((y) => setE(y.status === 404 ? t("No letter has this code. It was not issued here, or the code is wrong.") : y.status === 429 ? t("Too many tries. Wait a few minutes.") : y.message)).finally(() => setBusy(false)); };
  useEffect(() => { let c = ""; try { c = decodeURIComponent(location.hash.slice(1)); } catch { /* not a code */ } if (c) { setCode(spaced(c)); ask(c); } }, []);
  return <SitePage title={t("Check a letter")} intro={t("Every letter issued here has a code. Type it to see whether the letter is real.")} narrow>
    <form className="st-code" onSubmit={(y) => { y.preventDefault(); ask(code); }}><label><span>{t("Code on the letter")}</span><input className="mono" required autoComplete="off" spellCheck={false} value={code} onChange={(y) => setCode(y.target.value.toUpperCase())} /></label><button className="btn" disabled={busy}>{t("Check")}</button></form>
    <Err e={e} />
    {x && <section className="st-rc" role="status"><div className={"st-now " + (x.ended ? "stop" : "over")}><Icon name={x.ended ? "close" : "check"} size={26} /><div><b>{t(x.ended ? "Withdrawn: this letter does not count any more" : "This letter is real and counts")}</b></div></div>
      <dl className="st-dl"><dt>{t("Letter")}</dt><dd>{x.name}</dd><dt>{t("Number of the letter")}</dt><dd>{x.no}</dd><dt>{t("Issued by")}</dt><dd>{x.office}</dd><dt>{t("Issued on")}</dt><dd>{date(x.at)}</dd>{x.ended && <><dt>{t("Withdrawn on")}</dt><dd>{date(x.ended)}</dd></>}
        {x.shows.map((s) => <div key={s.key ?? s.label} className="both"><dt>{s.label}</dt><dd className="pre">{s.value}</dd></div>)}</dl><p className="st-quiet">{t("Compare this with the paper. If anything differs, the paper was changed.")}</p></section>}
  </SitePage>;
}
