"use client";
// next/link with the tenant in front of app addresses.
import Link from "next/link";
import { ComponentProps, forwardRef } from "react";
import { tp } from "@/lib/tenant";

type P = ComponentProps<typeof Link>;
const TLink = forwardRef<HTMLAnchorElement, P>(function TLink({ href, ...rest }, ref) {
  const h = typeof href === "string" ? tp(href) : href;
  return <Link ref={ref} href={h} {...rest} />;
});
export default TLink;
