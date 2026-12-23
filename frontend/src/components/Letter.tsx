"use client";
// An issued letter as a sheet of paper, with the code that proves it.
import RichText from "@lowcode/ui/RichText";
import { t } from "@/lib/i18n";
import { Issued, spaced } from "@/lib/letters";
import { qrPath } from "@/lib/qr";
import { withTenant } from "@/lib/tenant";

export default function LetterSheet({ x }: { x: Issued }) {
  const page = x.check || `${location.origin}${withTenant("/public/verify")}`; // the server knows the domain of the site
  const link = x.code ? `${page}#${x.code}` : "";
  const q = link ? qrPath(link) : undefined;
  return (
    <article className="lt-sheet" lang="th">
      {(x.ended || x.test) && <p className="lt-off">{t(x.ended ? "Withdrawn: this letter does not count any more" : "Test: not a real letter")}</p>}
      {(x.office || x.app) && <header className="lt-head">{x.office && <b>{x.office}</b>}{x.app && <span>{x.app}</span>}</header>}
      {x.body ? <RichText text={x.body} fill={{ values: x.values ?? {}, tables: x.tables }} /> : <p className="muted">{t("The text of this letter was destroyed with the data of the case.")}</p>}
      {q && <footer className="lt-foot">
        <svg viewBox={`0 0 ${q.size} ${q.size}`} width="96" height="96" shapeRendering="crispEdges" role="img" aria-label={t("QR code")}><path d={q.d} fill="#000" /></svg>
        <div><b>{t("Check that this letter is real")}</b><br />{t("Scan the code, or open the page and type it:")}<br /><span className="mono">{page.replace(/^https?:\/\//, "")}</span><br /><span className="mono">{spaced(x.code!)}</span></div>
      </footer>}
    </article>
  );
}
