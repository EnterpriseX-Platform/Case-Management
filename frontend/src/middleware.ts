// Passes the client address on to the API behind the /api rewrite, so the
// sign-in and file logs record the person's IP rather than this server's.
import { NextRequest, NextResponse } from "next/server";

export function middleware(req: NextRequest) {
  const h = new Headers(req.headers);
  const xff = h.get("x-forwarded-for") || h.get("x-real-ip") || h.get("cf-connecting-ip") || "";
  if (xff) h.set("x-forwarded-for", xff);
  return NextResponse.next({ request: { headers: h } });
}

export const config = { matcher: "/api/:path*" };
