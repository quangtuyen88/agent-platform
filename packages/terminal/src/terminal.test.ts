import assert from "node:assert/strict";
import test from "node:test";
import { runTerminalCommand } from "./index.ts";

test("terminal commands are audited and unsafe input is refused", async () => {
  const audits: string[] = [];
  const result = await runTerminalCommand({
    sessionId: "s",
    command: "git status",
    infoClass: "internal",
    canView: true,
    async exec() {
      return "clean";
    },
    async audit(_action, detail) {
      audits.push(String(detail.command));
    },
  });
  assert.equal(result.output, "clean");
  assert.deepEqual(audits, ["git status"]);
  await assert.rejects(() => runTerminalCommand({
    sessionId: "s",
    command: "echo ghu_nope",
    infoClass: "internal",
    canView: true,
    async exec() {
      return "";
    },
    async audit() {},
  }));
  await assert.rejects(() => runTerminalCommand({
    sessionId: "s",
    command: "pwd",
    infoClass: "confidential",
    canView: false,
    async exec() {
      return "";
    },
    async audit() {},
  }));
});
