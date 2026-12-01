"use client";
// next/navigation with the tenant handled: routers add it, usePathname drops it.
import { useParams, usePathname as usePathnameNext, useRouter as useRouterNext, useSearchParams, notFound, redirect } from "next/navigation";
import { useMemo } from "react";
import { stripTenant, tp } from "./tenant";

export { useParams, useSearchParams, notFound, redirect };

export function usePathname(): string {
  return stripTenant(usePathnameNext() ?? "/");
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
