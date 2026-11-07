import type { NextConfig } from "next";
import path from "node:path";

const nextConfig: NextConfig = {
  output: "standalone",
  devIndicators: false,
  poweredByHeader: false,
  async rewrites() {
    const apiBaseURL = (process.env.API_BASE_URL || "http://127.0.0.1:8080").replace(/\/$/, "");
    return [
      { source: "/api/v1/search/:path*", destination: `${apiBaseURL}/api/v1/search/:path*` },
      { source: "/api/auth/:path*", destination: `${apiBaseURL}/api/auth/:path*` },
      { source: "/api/stats/:path*", destination: `${apiBaseURL}/api/stats/:path*` },
      { source: "/api/v1/me/favorites/:path*", destination: `${apiBaseURL}/api/v1/me/favorites/:path*` },
      { source: "/api/v1/site/repository", destination: `${apiBaseURL}/api/v1/site/repository` },
      { source: "/api/v1/site/repository/star", destination: `${apiBaseURL}/api/v1/site/repository/star` },
    ];
  },
  outputFileTracingRoot: path.resolve(__dirname, ".."),
  turbopack: {
    root: path.resolve(__dirname, ".."),
  },
};

export default nextConfig;
