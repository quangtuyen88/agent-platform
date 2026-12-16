import assert from "node:assert/strict";
import test from "node:test";
import { claudeCodeCommand, commandFor } from "./index.ts";

test("claude command is headless and has no real credential", () => {
  const command = claudeCodeCommand({
    sessionId: "11111111-1111-4111-8111-111111111111",
    repo: "acme/app",
    task: "fix the typo",
    egressBaseUrl: "http://127.0.0.1:15001",
    runtime: "fake",
  });
  assert.deepEqual(command.command.slice(0, 2), ["claude", "-p"]);
  assert.equal(command.command[2], "fix the typo");
  assert.equal(command.env.ANTHROPIC_API_KEY, "placeholder");
  assert.equal(command.env.ANTHROPIC_BASE_URL, "http://127.0.0.1:15001/llm/anthropic");
  const blob = JSON.stringify(command);
  assert.equal(blob.includes("ghu_"), false);
  assert.equal(blob.includes("sk-ant-"), false);
  assert.equal(blob.includes("GITHUB_TOKEN"), false);
});

test("codex and openhands use placeholders and the egress base url", () => {
  const input = {
    sessionId: "11111111-1111-4111-8111-111111111111",
    repo: "acme/app",
    task: "fix the typo",
    egressBaseUrl: "http://127.0.0.1:15001",
    runtime: "codex" as const,
    infoClass: "confidential",
  };
  const codex = commandFor("codex", input);
  assert.equal(codex.command[0], "codex");
  assert.equal(codex.env.OPENAI_API_KEY, "placeholder");
  assert.equal(codex.env.INFO_CLASS, "confidential");
  const hands = commandFor("openhands", input);
  assert.equal(hands.command[0], "openhands");
  assert.equal(JSON.stringify(hands).includes("sk-ant-"), false);
});
