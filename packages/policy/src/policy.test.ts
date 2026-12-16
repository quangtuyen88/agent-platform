import assert from "node:assert/strict";
import test from "node:test";
import { assertSecretRef, canRaise, canViewSession, decideClass, phase1Allows, riskStatus, routeModel, toolAllowed } from "./index.ts";

test("internal and confidential are known, unknown classes fail closed", () => {
  assert.equal(phase1Allows("internal"), true);
  assert.equal(phase1Allows(" Internal "), true);
  assert.equal(phase1Allows("confidential"), true);
  assert.equal(phase1Allows(""), false);
  assert.equal(decideClass("confidential").allow, true);
  const denied = decideClass("secret");
  assert.equal(denied.allow, false);
  assert.match(denied.guidance, /fails closed/);
});

test("class can rise and cannot fall", () => {
  assert.equal(canRaise("internal", "confidential").allow, true);
  assert.equal(canRaise("confidential", "internal").reason, "no_downgrade");
});

test("confidential viewers and tools are narrower", () => {
  assert.equal(canViewSession("internal", { maxClass: "internal" }), true);
  assert.equal(canViewSession("confidential", { maxClass: "internal" }), false);
  assert.equal(canViewSession("confidential", { maxClass: "internal", groups: ["group:confidential-cleared"] }), true);
  assert.equal(toolAllowed("confidential", "prod-logs-mcp"), true);
  assert.equal(toolAllowed("internal", "prod-logs-mcp"), false);
});

test("model route follows the class and ignores an agent request for the other route", () => {
  assert.equal(routeModel("confidential", "vllm").route, "local");
  assert.equal(routeModel("confidential", "claude-sonnet").reason, "external_model_blocked");
  assert.equal(routeModel("internal", "claude-sonnet").route, "external-approved");
  assert.equal(routeModel("internal", "vllm").allow, false);
});

test("agent reason is not an input to the risk status", () => {
  assert.equal(riskStatus("egress", "hooks.example.com", 443), "pending");
  assert.equal(riskStatus("egress", "", 443), "invalid");
  assert.throws(() => assertSecretRef("ghu_real"), /secret_ref/);
  assert.doesNotThrow(() => assertSecretRef("aws:agent-platform/github-app-private-key"));
});
