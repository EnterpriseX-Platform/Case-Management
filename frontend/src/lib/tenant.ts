// The tenant is the first segment of every address: /{tenant}/home, /{tenant}/cases/…
// Pages are written without it; links, navigation and API calls add it here.

const ROOT_PAGES = new Set(["", "admin", "start", "idp", "welcome"]); // addresses outside every tenant

let override = "";

/** Used by pages outside a tenant (the platform page) to talk to the home tenant. */
export function setTenantOverride(t: string) { override = t; }

/** The tenant of the current address ("" outside a tenant). */
export function tenant(): string {
  if (typeof window === "undefined") return override;
  const seg = window.location.pathname.split("/")[1] ?? "";
  return ROOT_PAGES.has(seg) ? override : seg;
}

/** An app address with the tenant in front: /cases/1 → /acme/cases/1. */
export function tp(href: string): string {
  const t = tenant();
  if (!t || !href.startsWith("/") || href.startsWith("//") || href.startsWith(`/${t}/`) || href === `/${t}` || href.startsWith("/api/")) return href;
  return `/${t}${href}`;
}

/** The address without the tenant: /acme/cases/1 → /cases/1. */
export function stripTenant(path: string): string {
  const t = tenant();
  if (t && (path === `/${t}` || path.startsWith(`/${t}/`))) return path.slice(t.length + 1) || "/";
  return path;
}

/** Browser storage key of this tenant (sessions are per tenant). */
export function tkey(base: string): string {
  const t = tenant();
  return t ? `${base}.${t}` : base;
}

// Every same-site API call carries the tenant (X-Tenant), whoever makes it.
if (typeof window !== "undefined" && !(window as any).__cmTenantFetch) {
  (window as any).__cmTenantFetch = true;
  const orig = window.fetch.bind(window);
  window.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === "string" ? input : input instanceof URL ? input.pathname : input.url;
    const t = tenant();
    if (t && (url.startsWith("/api/") || url.startsWith(window.location.origin + "/api/"))) {
      const h = new Headers(init?.headers ?? (input instanceof Request ? input.headers : undefined));
      if (!h.has("X-Tenant")) h.set("X-Tenant", t);
      return orig(input, { ...init, headers: h });
    }
    return orig(input, init);
  };
}
