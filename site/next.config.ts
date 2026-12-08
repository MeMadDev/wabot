import type { NextConfig } from "next";
import { PETS_URL } from "./lib/config";

const nextConfig: NextConfig = {
  experimental: {
    // app/ has two root layouts ((main) and (pets)), so unmatched URLs need
    // app/global-not-found.tsx.
    globalNotFound: true,
  },
  async redirects() {
    return [{ source: "/pet-shop", destination: `${PETS_URL}/`, permanent: true }];
  },
  async headers() {
    return [
      {
        // Files are versioned by name (-vN), so they can be cached forever.
        source: "/pets-media/:path*",
        headers: [{ key: "Cache-Control", value: "public, max-age=31536000, immutable" }],
      },
    ];
  },
};

export default nextConfig;
