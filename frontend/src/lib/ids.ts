"use client";
// Fills the table of names and ids (href.ts) for who is signed in: that of the
// organisation, inside an app that of the app. Pages for everybody ask for
// nothing: a site says its own ids, the public pages learn those they list.
import { useEffect } from "react";
import { api, ApiError, SESSION_BACK } from "./api";
import { setIds, strangers, type IdTable } from "./href";
import { appHere, draftOf, hereLink, tenant } from "./tenant";

let asked = "", got = ""; // for which person and app
const looked = new Set<string>(); // ids nobody knew: asked about once each

function load(of: string) {
  asked = of;
  api.get<IdTable>("/api/ids").then((x) => { if (asked === of) { got = of; setIds(x ?? {}); } })
    .catch((x: ApiError) => { if (asked === of && x.status !== 404) asked = ""; }); // 404, an older server: everything goes on with names
}

/** here: anything that changes with the address or with the table. */
export function useIdTable(me: string | undefined, here: string) {
  const of = me && tenant() ? [me, tenant(), appHere(), draftOf() ? "draft" : ""].join("|") : "";
  useEffect(() => {
    if (!of) return;
    if (asked !== of) return load(of);
    const more = got === of ? strangers(hereLink()?.[1] ?? "").filter((x) => !looked.has(x)) : [];
    if (!more.length) return;
    for (const x of more) looked.add(x);
    load(of); // made after the table was read
  }, [of, here]);
  useEffect(() => {
    if (!of) return;
    const f = () => load(of);
    window.addEventListener(SESSION_BACK, f);
    return () => window.removeEventListener(SESSION_BACK, f);
  }, [of]);
}
