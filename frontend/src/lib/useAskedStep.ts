"use client";
import { useEffect } from "react";
import { useSearchParams } from "@/lib/nav";

/** Opens the step an address asks for (?step=…), once the page can; asking for the same one again works too. */
export function useAskedStep(ready: boolean, open: (node: string) => void) {
  const step = useSearchParams().get("step");
  useEffect(() => {
    if (!ready || !step) return;
    open(step);
    window.history.replaceState(null, "", window.location.pathname);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, step]);
}
