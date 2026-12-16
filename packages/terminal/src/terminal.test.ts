import assert from "node:assert/strict";
import test from "node:test";
import { kubectlExecArgs, runArgv, runTerminalCommand } from "./index.ts";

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

test("kubectl exec argv targets the session pod and a real process runs", async () => {
  const id = "11111111-1111-4111-8111-111111111111";
  const argv = kubectlExecArgs(id, "sandboxes", "git status");
  assert.deepEqual(argv.slice(0, 6), ["kubectl", "exec", "-n", "sandboxes", `sb-${id}`, "-c"]);
  assert.equal(argv.at(-1), "git status");
  assert.equal(await runArgv(["node", "-e", "process.stdout.write('ran')"]), "ran");
  assert.throws(() => kubectlExecArgs("../evil", "sandboxes", "pwd"));
});
