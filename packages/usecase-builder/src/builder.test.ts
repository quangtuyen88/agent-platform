import assert from "node:assert/strict";
import test from "node:test";
import { validateUseCase } from "./index.ts";

test("a use case needs its fields and a real filter or cron", () => {
  const parsed = validateUseCase(`name: notes
agent: claude-code
principal: sa:notes
env_profile: light
info_class: internal
trigger:
  kind: schedule
  cron: "0 9 * * 1"
`);
  assert.equal(parsed.cron, "0 9 * * 1");
  assert.throws(() => validateUseCase("name: x\nagent: y\nprincipal: z\nenv_profile: light\ninfo_class: internal\nkind: event\n"), /CEL filter/);
  assert.throws(() => validateUseCase("name: x\nagent: y\nprincipal: z\nenv_profile: light\ninfo_class: internal\nsecret: ghp_nope\n"), /secret/);
});
