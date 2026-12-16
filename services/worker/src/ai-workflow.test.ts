import assert from "node:assert/strict";
import test from "node:test";
import { runAIWorkflow } from "./ai-workflow.ts";

test("an AI workflow runs agent and code steps in order", async () => {
  const seen: string[] = [];
  const results = await runAIWorkflow(
    [{ kind: "code", name: "checkout" }, { kind: "agent", name: "fix" }, { kind: "code", name: "open-pr" }],
    async (step) => {
      seen.push(step.kind);
      return step.name;
    },
  );
  assert.deepEqual(seen, ["code", "agent", "code"]);
  assert.deepEqual(results, ["checkout", "fix", "open-pr"]);
});
