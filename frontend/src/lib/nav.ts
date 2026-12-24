"use client";
// next/navigation with the tenant handled: routers add it, usePathname drops it.
import { useParams, usePathname as usePathnameNext, useRouter as useRouterNext, useSearchParams, notFound, redirect } from "next/navigation";
import { useMemo, useRef } from "react";
import { toIds } from "./href";
import { stripTenant, tp } from "./tenant";

export { useParams, useSearchParams, notFound, redirect };

export function usePathname(): string {
  return stripTenant(usePathnameNext() ?? "/");
}

/** The path under the words the page was first met by. It stays when the address turns from names to ids:
 *  for whatever happens once with every new page. */
export function usePagePath(): string {
  const path = usePathname(), met = useRef(path);
  if (toIds(met.current) !== toIds(path)) met.current = path;
  return met.current;
}

export function useRouter() {
  const r = useRouterNext();
  return useMemo(() => ({
    ...r,
    push: (href: string, o?: Parameters<typeof r.push>[1]) => r.push(tp(href), o),
    replace: (href: string, o?: Parameters<typeof r.replace>[1]) => r.replace(tp(href), o),
    prefetch: (href: string) => r.prefetch(tp(href)),
  }), [r]);
}
