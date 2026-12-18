import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "export",
  reactCompiler: true,
  // File change events don't reach the dev container through Docker Desktop's bind mount, so poll instead.
  ...(process.env.NEXT_WATCH_POLL_INTERVAL_MS && {
    watchOptions: { pollIntervalMs: Number(process.env.NEXT_WATCH_POLL_INTERVAL_MS) },
  }),
};

export default nextConfig;
