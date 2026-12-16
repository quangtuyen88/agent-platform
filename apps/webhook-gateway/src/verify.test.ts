import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import test from "node:test";
import { normalizeGitHub, verifyAlert, verifyGitHub, verifyGitLab } from "./verify.ts";

test("github webhook signature and normalization", () => {
  const body = JSON.stringify({ sender: { login: "ada" }, label: { name: "flaky-test" }, repository: { full_name: "org/service-a" } });
  const header = `sha256=${createHmac("sha256", "secret").update(body).digest("hex")}`;
  assert.equal(verifyGitHub("secret", body, header), true);
  assert.equal(verifyGitHub("secret", body, "sha256=nope"), false);
  const event = normalizeGitHub("issues", body);
  assert.equal((event.label as { name: string }).name, "flaky-test");
  assert.equal(verifyGitLab("gl", "gl"), true);
  assert.equal(verifyAlert("alert", "Bearer alert"), true);
  assert.equal(verifyAlert("alert", "Bearer other"), false);
});
