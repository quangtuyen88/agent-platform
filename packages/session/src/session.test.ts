import assert from "node:assert/strict";
import test from "node:test";
import { InfoClassError, assertNoCredential, createMemoryStore, createSession, raiseSessionClass, takeoverSession } from "./index.ts";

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

test("a cleared principal can open confidential and another person can take over", async () => {
  const store = createMemoryStore();
  const owner = await store.upsertPrincipal({ ssoSub: "ada", name: "Ada", maxClass: "confidential" });
  const next = await store.upsertPrincipal({ ssoSub: "bea", name: "Bea", maxClass: "confidential" });
  const account = await store.upsertServiceAccount({ name: "sa:flaky-fixer", maxClass: "internal" });
  assert.equal(account.kind, "service_account");
  let started = false;
  const session = await createSession(
    store,
    owner,
    { repo: "acme/app", task: "read the payroll summary", infoClass: "confidential", triggerSource: "web" },
    { async start() { started = true; return { workflowId: "wf" }; } },
  );
  assert.equal(started, true);
  assert.equal(session.infoClassId, "confidential");
  const taken = await takeoverSession(store, session.id, next);
  assert.equal(taken.ownerId, next.id);
  await assert.rejects(() => raiseSessionClass(store, session.id, "internal", next.id), InfoClassError);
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
