"use client";
// What this site keeps in the browser of a visitor (all of it: lib/stored.ts).
import { SitePage } from "@/components/site/parts";
import { t } from "@/lib/i18n";
import { STORED } from "@/lib/stored";

const FOR_OFFICIALS = /^(cm_oidc|cm\.(side|recent|exportCols|studio|flash|viewAs|lit))/;
export default function Cookies() {
  return <SitePage title={t("Cookies")} intro={t("This site keeps only what it needs to work and what you chose yourself. Nothing follows you, and nothing is passed on to anybody else, so there is nothing to agree to.")}>
    <ul className="st-rows st-plain">{STORED.filter((x) => !FOR_OFFICIALS.test(x.key)).map((x) => <li key={x.key}><span><b>{t(x.why)}</b><span className="mono">{x.key}</span></span><small>{t(x.need ? "Needed" : "Your choice")}<br />{t(x.keep)}</small></li>)}</ul>
    <p className="st-quiet">{t("You can clear all of it in the settings of your browser. You are then signed out, and your choices are gone.")}</p></SitePage>;
}
