// A small page of an app in a look: real words in its own lettering, its frame,
// figures, a chart, a list and a button. An SVG scales it to any width.
import { t } from "@lowcode/core/i18n";
import { BASE, over } from "./design";
import { type Theme, themeVars } from "./theme";

const DAY: Theme = { header: "#ffffff", design: { ground: "#f4f4f4", surface: "#ffffff", ink: "#161616" } };
const ROWS = [["Office chairs", "142,000"], ["Laser printers", "186,600"], ["Network equipment", "1,250,000"]];

export default function MiniPage({ theme, name, sign }: { theme: Theme; name?: string; sign?: string }) {
  const th = over(over(BASE, DAY), theme), d = th.design!, nav = d.nav ?? "side", bars = [46, 72, 58, 88, 64];
  const brand = <span className="lm-brand"><i>{sign ?? "งป"}</i><b>{name ?? t("Budget request")}</b></span>;
  const menu = <div className="lm-nav">{nav === "rail" && brand}{["Home", "My work", "Cases", "Overview"].map((x, i) => <span key={x} className={i ? "" : "on"}>{t(x)}</span>)}</div>;
  return <svg className="lm-svg" viewBox="0 0 480 300" aria-hidden><foreignObject width="480" height="300">
    <div className={`lm lm-${nav} lm-m-${d.mark ?? "bar"} lm-c-${d.card ?? "flat"} lm-t-${d.table ?? "head"} lm-b-${d.button ?? "corner"}${d.head === "band" ? " lm-band" : ""}`} style={{ ...themeVars(th), fontFamily: "var(--font)" } as React.CSSProperties}>
      {nav === "rail" && menu}
      <div className="lm-r"><div className="lm-bar">{nav !== "rail" && brand}<em /><em className="lm-me" /></div>
        {nav === "top" && menu}
        <div className="lm-in">{nav === "side" && menu}
          <div className="lm-page"><div className="lm-head"><strong>{t("Overview")}</strong><u>{t("New")}</u></div>
            <div className="lm-two"><div className="lm-card lm-fig"><b>24</b><span>{t("Waits for you")}</span></div>
              <div className="lm-card lm-ch">{bars.map((h, i) => <i key={i} style={{ height: `${h}%`, background: `var(--series-${i + 1}, var(--cds-interactive))` }} />)}</div></div>
            <div className="lm-card lm-list"><p><span>{t("Title")}</span><span>{t("Amount (baht)")}</span></p>{ROWS.map(([a, b]) => <p key={a}><span>{t(a)}</span><span>{b}</span></p>)}</div>
          </div></div></div>
    </div></foreignObject></svg>;
}
