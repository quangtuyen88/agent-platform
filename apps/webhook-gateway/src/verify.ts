import { createHmac, timingSafeEqual } from "node:crypto";

export function verifyGitHub(secret: string, body: string, header: string): boolean {
  const expected = `sha256=${createHmac("sha256", secret).update(body).digest("hex")}`;
  return safeEqual(expected, header);
}

export function verifyGitLab(secret: string, header: string): boolean {
  return safeEqual(secret, header);
}

export function verifyAlert(secret: string, header: string): boolean {
  return safeEqual(secret, header.replace(/^Bearer /, ""));
}

export function normalizeGitHub(eventName: string, body: string): Record<string, unknown> {
  const payload = JSON.parse(body) as { sender?: { login?: string }; label?: unknown; repository?: unknown };
  return {
    source: "github",
    type: eventName,
    sender: payload.sender ?? {},
    label: payload.label ?? {},
    repository: payload.repository ?? {},
    platform_generated: (payload.sender?.login ?? "").includes("agent-platform[bot]"),
  };
}

function safeEqual(left: string, right: string): boolean {
  const a = Buffer.from(left);
  const b = Buffer.from(right);
  if (a.length !== b.length) return false;
  return timingSafeEqual(a, b);
}
