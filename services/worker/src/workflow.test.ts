import assert from "node:assert/strict";
import test from "node:test";
import { TestWorkflowEnvironment } from "@temporalio/testing";
import { Worker } from "@temporalio/worker";
import { SessionWorkflow, type SessionResult } from "./workflows";

const input = {
  sessionId: "11111111-1111-4111-8111-111111111111",
  repo: "acme/app",
  task: "fix the typo",
  infoClass: "internal",
  trigger: "web",
};

test("session workflow provisions, records the PR, and deletes the sandbox", async () => {
  const env = await TestWorkflowEnvironment.createLocal();
  const states: string[] = [];
  let deleted = false;
  try {
    const worker = await Worker.create({
      connection: env.nativeConnection,
      taskQueue: "sessions",
      workflowsPath: require.resolve("./workflows"),
      activities: {
        async recordState(_id: string, state: string) {
          states.push(state);
        },
        async audit() {},
        async createWorkspace() {
          return { name: "sb-test", namespace: "sandboxes" };
        },
        async runAgent() {
          return { prUrl: "https://github.com/acme/app/pull/7" };
        },
        async recordMessages() {},
        async mirror() {},
        async deleteWorkspace() {
          deleted = true;
        },
      },
    });
    const result = await worker.runUntil(
      env.client.workflow.execute(SessionWorkflow, {
        taskQueue: "sessions",
        workflowId: "session-test",
        args: [input],
      }),
    );
    const typed = result as SessionResult;
    assert.equal(typed.status, "completed");
    assert.equal(typed.prUrl, "https://github.com/acme/app/pull/7");
    assert.deepEqual(states, ["provisioning", "running", "completed"]);
    assert.equal(deleted, true);
  } finally {
    await env.teardown();
  }
});

test("a failed agent still deletes the sandbox", async () => {
  const env = await TestWorkflowEnvironment.createLocal();
  let deleted = false;
  const states: string[] = [];
  try {
    const worker = await Worker.create({
      connection: env.nativeConnection,
      taskQueue: "sessions-fail",
      workflowsPath: require.resolve("./workflows"),
      activities: {
        async recordState(_id: string, state: string) {
          states.push(state);
        },
        async audit() {},
        async createWorkspace() {
          return { name: "sb-test", namespace: "sandboxes" };
        },
        async runAgent() {
          throw new Error("agent failed");
        },
        async recordMessages() {},
        async mirror() {},
        async deleteWorkspace() {
          deleted = true;
        },
      },
    });
    await assert.rejects(() =>
      worker.runUntil(
        env.client.workflow.execute(SessionWorkflow, {
          taskQueue: "sessions-fail",
          workflowId: "session-fail",
          args: [input],
        }),
      ),
    );
    assert.equal(deleted, true);
    assert.equal(states.includes("failed"), true);
  } finally {
    await env.teardown();
  }
});
