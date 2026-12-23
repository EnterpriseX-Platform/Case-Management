"use client";
// Everything this site keeps in the browser. When something new is kept, it
// is added here (test/cookies.test.ts checks that nothing is left out).
import { t } from "@/lib/i18n";
import { STORED } from "@/lib/stored";
import { Page } from "@/components/ui";

export default function Cookies() {
  return <Page title={t("Cookies")}>
    <p className="ck-p">{t("This site keeps only what it needs to work and what you chose yourself. Nothing follows you, and nothing is passed on to anybody else, so there is nothing to agree to.")}</p>
    <div className="tbl-fit"><table className="tbl st"><thead><tr><th>{t("Name")}</th><th>{t("What it is for")}</th><th>{t("Kind")}</th><th>{t("Kept for")}</th></tr></thead>
      <tbody>{STORED.map((x) => <tr key={x.key}><td className="mono small">{x.key}</td><td>{t(x.why)}</td><td>{t(x.need ? "Needed" : "Your choice")}</td><td>{t(x.keep)}</td></tr>)}</tbody></table></div>
    <p className="small muted">{t("You can clear all of it in the settings of your browser. You are then signed out, and your choices are gone.")}</p>
  </Page>;
}
