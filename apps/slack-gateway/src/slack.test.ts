import assert from "node:assert/strict";
import test from "node:test";
import { createHmac } from "node:crypto";
import { parseRepo, taskFromMention, verifySlackSignature } from "./parse";

test("parses a repo mention and the task", () => {
  const text = "<@U123> fix the typo repo:acme/app";
  assert.equal(parseRepo(text), "acme/app");
  assert.equal(taskFromMention(text), "fix the typo");
});

test("rejects a missing or stale slack signature", () => {
  const secret = "slack-secret";
  const body = "{}";
  const timestamp = String(Math.floor(Date.now() / 1000));
  const signature = `v0=${createHmac("sha256", secret).update(`v0:${timestamp}:${body}`).digest("hex")}`;
  assert.equal(verifySlackSignature(secret, timestamp, body, signature), true);
  assert.equal(verifySlackSignature(secret, timestamp, body, "v0=dead"), false);
  assert.equal(verifySlackSignature(secret, "1", body, signature), false);
});
