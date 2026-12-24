"use client";
// The kinds of request a case type offers, a card each: what a person chooses
// here goes into the case, so it is not asked again.
import { t } from "@/lib/i18n";
import type { OfferCard } from "@/lib/pick";
import { tx } from "@lowcode/core/text";

export default function Offers({ list, busy, heading, choose }: { list: OfferCard[]; busy?: string; /** beside the word that one chooses here */ heading: string; choose: (o: OfferCard) => void }) {
  return (
    <section className="of" aria-label={t("Kinds of request")}>
      <h2>{heading} <span>· {t("Choose the kind of request")}</span></h2>
      <ul>{list.map((o) => (
        <li key={o.key}><button type="button" disabled={!!busy || o.shut} onClick={() => choose(o)}>
          {tx(o.tag) && <span className="of-t">{tx(o.tag)}</span>}
          <b>{tx(o.label)}</b>
          {tx(o.text) && <span>{tx(o.text)}</span>}
          <span className="of-f"><span>{o.vars && `${t("Sent in")} ${o.sent} ${t("requests")}`}</span><span className={o.shut ? "" : "of-go"}>{o.shut ? t("Not open now") : busy === o.key ? t("Opening…") : `${tx(o.go) || t("Fill in the form")} →`}</span></span>
        </button></li>))}</ul>
    </section>
  );
}
