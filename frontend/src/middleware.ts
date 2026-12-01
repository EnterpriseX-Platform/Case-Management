// Passes the client address on to the API behind the /api rewrite, so the
// sign-in and file logs record the person's IP rather than this server's.
import { NextRequest, NextResponse } from "next/server";

export function middleware(req: NextRequest) {
  const h = new Headers(req.headers);
  // the rewrite proxy drops X-Forwarded-For, so pass the nearest client hop on
  const ip = h.get("cf-connecting-ip") || h.get("x-real-ip") || (h.get("x-forwarded-for") ?? "").split(",")[0].trim();
  h.delete("x-client-ip"); // never trust one sent by the browser
  if (ip) h.set("x-client-ip", ip);
  return NextResponse.next({ request: { headers: h } });
}

export const config = { matcher: "/api/:path*" };
