import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  agentRules: false,
  transpilePackages: [
    "@agent-platform/api-types",
    "@agent-platform/changes",
    "@agent-platform/usecase-builder",
    "@agent-platform/db",
    "@agent-platform/kpi",
    "@agent-platform/oidc",
    "@agent-platform/policy",
    "@agent-platform/preview",
    "@agent-platform/session",
    "@agent-platform/terminal",
  ],
};

export default nextConfig;
