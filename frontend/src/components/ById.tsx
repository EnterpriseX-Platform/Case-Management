"use client";
// An old address says a thing by its name. The page opens by it, and as soon as
// the ids are known the address says the id: without a step in the history and
// without drawing the page anew, so nothing typed is lost.
import { useEffect } from "react";
import { toIds } from "@/lib/href";
import { useIdTable } from "@/lib/ids";
import { usePathname, useSearchParams } from "@/lib/nav";
import { hereLink } from "@/lib/tenant";
import { useIds } from "@/lib/useIds";

/** me: who is signed in and may ask for the ids; a site brings its own. Stands inside a Suspense, for the words behind the "?". */
export default function ById({ me }: { me?: string }) {
  const at = `${useIds()} ${usePathname()}?${useSearchParams()}`;
  useIdTable(me, at);
  useEffect(() => {
    const [front, link] = hereLink() ?? ["", ""], to = toIds(link), came = history.state?.cmIn as string | undefined;
    // without the marks of the router, else it lets the call pass by and writes the old address back later (see stayIn)
    if (to !== link) history.replaceState(came ? { cmIn: came } : null, "", front + to);
  }, [at]);
  return null;
}
