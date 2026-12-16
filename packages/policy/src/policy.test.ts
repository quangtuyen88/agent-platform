import assert from "node:assert/strict";
import test from "node:test";
import { decideClass, phase1Allows } from "./index.ts";

test("only internal is allowed", () => {
  assert.equal(phase1Allows("internal"), true);
  assert.equal(phase1Allows(" Internal "), true);
  assert.equal(phase1Allows("confidential"), false);
  assert.equal(phase1Allows(""), false);
  const denied = decideClass("confidential");
  assert.equal(denied.allow, false);
  assert.match(denied.guidance, /fails closed/);
});
