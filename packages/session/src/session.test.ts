import assert from "node:assert/strict";
import test from "node:test";
import { InfoClassError, assertNoCredential, createMemoryStore, createSession } from "./index.ts";

test("confidential sessions are rejected and never started", async () => {
  const store = createMemoryStore();
  const principal = await store.upsertPrincipal({ ssoSub: "ada", name: "Ada" });
  const starts: unknown[] = [];
  await assert.rejects(
    () =>
      createSession(store, principal, { repo: "acme/app", task: "read payroll", infoClass: "confidential", triggerSource: "web" }, {
        async start(input) {
          starts.push(input);
          return { workflowId: "should-not-run" };
        },
      }),
    (err: unknown) => err instanceof InfoClassError && /fails closed/.test(err.message),
  );
  assert.equal(starts.length, 0);
  assert.equal((await store.listSessions({})).length, 0);
});

test("internal session starts a workflow without credentials", async () => {
  const store = createMemoryStore();
  const principal = await store.upsertPrincipal({ ssoSub: "ada", name: "Ada" });
  let started: unknown;
  const session = await createSession(
    store,
    principal,
    { repo: "acme/app", task: "fix the typo", infoClass: "internal", triggerSource: "web" },
    {
      async start(input) {
        started = input;
        assertNoCredential(input);
        return { workflowId: `session-${input.sessionId}` };
      },
    },
  );
  assert.equal(session.infoClassId, "internal");
  assert.equal(session.state, "queued");
  assert.equal((started as { repo: string }).repo, "acme/app");
  const events = await store.listEvents(session.id, 0);
  assert.equal(events[0]?.kind, "state");
});

test("a task that contains a token is rejected", async () => {
  const store = createMemoryStore();
  const principal = await store.upsertPrincipal({ ssoSub: "ada", name: "Ada" });
  await assert.rejects(() =>
    createSession(store, principal, { repo: "acme/app", task: "use ghu_notreal", infoClass: "internal", triggerSource: "slack" }, {
      async start() {
        return { workflowId: "nope" };
      },
    }),
  );
});
