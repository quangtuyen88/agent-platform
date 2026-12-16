import { createHmac, timingSafeEqual } from "node:crypto";

export function parseRepo(text: string): string | null {
  const match = text.match(/(?:^|\s)repo:([A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+)\b/);
  return match?.[1] ?? null;
}

export function taskFromMention(text: string): string {
  return text.replace(/<@[^>]+>/g, "").replace(/repo:[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+/g, "").trim();
}

export function verifySlackSignature(secret: string, timestamp: string, body: string, signature: string): boolean {
  const ts = Number(timestamp);
  if (!Number.isFinite(ts)) return false;
  const age = Math.abs(Math.floor(Date.now() / 1000) - ts);
  if (age > 60 * 5) return false;
  const digest = `v0=${createHmac("sha256", secret).update(`v0:${timestamp}:${body}`).digest("hex")}`;
  const left = Buffer.from(digest);
  const right = Buffer.from(signature);
  return left.length === right.length && timingSafeEqual(left, right);
}
