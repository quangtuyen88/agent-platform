import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  transpilePackages: [
    "@agent-platform/api-types",
    "@agent-platform/db",
    "@agent-platform/policy",
    "@agent-platform/session",
  ],
};

export default nextConfig;
