/** @type {import('next').NextConfig} */
const api = process.env.API_URL || "http://localhost:8080";
const idp = process.env.IDP_URL || "http://localhost:8090";
export default {
  output: "standalone",
  async rewrites() {
    return [
      { source: "/api/:path*", destination: `${api}/api/:path*` },
      { source: "/:tenant/api/:path*", destination: `${api}/:tenant/api/:path*` },
      { source: "/idp/:path*", destination: `${idp}/idp/:path*` },
      { source: "/idp", destination: `${idp}/idp` },
      { source: "/:tenant/idp/:path*", destination: `${idp}/:tenant/idp/:path*` },
      { source: "/:tenant/idp", destination: `${idp}/:tenant/idp` },
    ];
  },
};
