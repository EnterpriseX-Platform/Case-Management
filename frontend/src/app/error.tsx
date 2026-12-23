"use client";
// A page that broke while it was drawn. What was typed on it is lost only when
// it is left, so it is drawn again first.
import Nothing from "@/components/Nothing";
import { t } from "@/lib/i18n";
import { siteNow, tp } from "@/lib/tenant";

export default function PageError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return <div className="page nf"><Nothing title={t("This page cannot be shown just now")}
    actions={<><button type="button" className="btn" onClick={reset}>{t("Try again")}</button><a className="btn-o" href={tp(siteNow() ? "/" : "/home")}>{t("Go to the first page")}</a></>}>
    {t("Try again. If it stays like this, tell an administrator which page it was.")}</Nothing>
    <p className="small muted dev-only mono">{error.message}</p></div>;
}
