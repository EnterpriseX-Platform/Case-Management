"use client";
// next/link with the tenant in front of app addresses, and ids in them for names.
import Link from "next/link";
import { ComponentProps, forwardRef } from "react";
import { otherFrame, tp } from "@/lib/tenant";
import { useIds } from "@/lib/useIds";

type P = ComponentProps<typeof Link>;
const TLink = forwardRef<HTMLAnchorElement, P>(function TLink({ href, ...rest }, ref) {
  useIds();
  const h = typeof href === "string" ? tp(href) : href;
  // the frame around the page is not drawn anew by a change of page within the browser
  if (typeof h === "string" && otherFrame(h)) { const { prefetch: _p, replace: _r, scroll: _s, shallow: _w, passHref: _h, legacyBehavior: _l, locale: _c, as: _a, ...a } = rest; return <a ref={ref} href={h} {...a} />; }
  return <Link ref={ref} href={h} {...rest} />;
});
export default TLink;
