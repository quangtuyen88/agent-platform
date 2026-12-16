import assert from "node:assert/strict";
import test from "node:test";
import { TestWorkflowEnvironment } from "@temporalio/testing";
import { Worker } from "@temporalio/worker";
import { SessionWorkflow, approvalSignal, takeoverSignal, type SessionResult } from "./workflows";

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

test("an approval signal resumes the agent and takeover records the new owner", async () => {
  const env = await TestWorkflowEnvironment.createLocal();
  const states: string[] = [];
  let applied = "";
  let owner = "";
  let attempts = 0;
  try {
    const worker = await Worker.create({
      connection: env.nativeConnection,
      taskQueue: "sessions-approval",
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
          attempts += 1;
          if (attempts === 1) return { status: "waiting_approval" };
          return { prUrl: "https://github.com/acme/app/pull/9" };
        },
        async recordMessages() {},
        async mirror() {},
        async deleteWorkspace() {},
        async applyApproval(_id: string, payload: string) {
          applied = payload;
        },
        async changeOwner(_id: string, next: string) {
          owner = next;
        },
      },
    });
    const result = await worker.runUntil(async () => {
      const handle = await env.client.workflow.start(SessionWorkflow, {
        taskQueue: "sessions-approval",
        workflowId: "session-approval",
        args: [input],
      });
      for (let i = 0; i < 50 && !states.includes("waiting_approval"); i += 1) {
        await new Promise((resolve) => setTimeout(resolve, 20));
      }
      await handle.signal(approvalSignal, "{\"status\":\"approved\"}");
      await handle.signal(takeoverSignal, "22222222-2222-4222-8222-222222222222");
      return handle.result();
    });
    const typed = result as SessionResult;
    assert.equal(typed.prUrl, "https://github.com/acme/app/pull/9");
    assert.equal(applied, "{\"status\":\"approved\"}");
    assert.equal(owner, "22222222-2222-4222-8222-222222222222");
    assert.equal(states.includes("waiting_approval"), true);
  } finally {
    await env.teardown();
  }
});
