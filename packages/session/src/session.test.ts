import assert from "node:assert/strict";
import test from "node:test";
import { InfoClassError, assertNoCredential, createMemoryStore, createSession, openTriggeredSession, raiseSessionClass, takeoverSession, validateIntegration } from "./index.ts";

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

test("a triggered match opens a session for the service account", async () => {
  const store = createMemoryStore();
  const session = await openTriggeredSession(
    store,
    {
      principalName: "sa:notes",
      agentName: "meeting-minutes",
      repo: "acme/docs",
      task: "write the notes",
      infoClass: "internal",
      triggerSource: "schedule",
    },
    { async start() { return { workflowId: "wf" }; } },
  );
  assert.equal(session.triggerSource, "schedule");
  assert.equal(session.agentId, "cccccccc-cccc-4ccc-8ccc-cccccccccccc");
  assert.equal(session.repo, "acme/docs");
});

test("integrations keep a secret ref and hide another user's personal row", async () => {
  const store = createMemoryStore();
  const ada = await store.upsertPrincipal({ ssoSub: "ada", name: "Ada" });
  const bo = await store.upsertPrincipal({ ssoSub: "bo", name: "Bo" });
  assert.throws(() => validateIntegration({ provider: "github", scope: "user", secretRef: "ghp_notasecret" }), /secret_ref/);
  const personal = await store.saveIntegration(validateIntegration({ provider: "github", scope: "user", secretRef: "aws-secretsmanager:github/ada" }) && {
    provider: "github",
    scope: "user",
    principalId: ada.id,
    secretRef: "aws-secretsmanager:github/ada",
  });
  await store.saveIntegration({
    provider: "slack",
    scope: "shared",
    principalId: ada.id,
    secretRef: "aws-secretsmanager:slack/shared",
  });
  const visible = await store.listIntegrations(bo.id);
  assert.equal(visible.some((item) => item.secretRef.includes("github/ada")), false);
  assert.equal(visible.some((item) => item.scope === "shared"), true);
  await store.deleteIntegration(personal.id, ada.id);
  assert.equal((await store.listIntegrations(ada.id)).some((item) => item.id === personal.id), false);
});

test("webhook pull requests keep author kind", async () => {
  const store = createMemoryStore();
  await store.upsertPullRequest({ repo: "acme/app", number: 7, url: "https://github.com/acme/app/pull/7", authorKind: "agent", merged: false });
  await store.upsertPullRequest({ repo: "acme/app", number: 8, url: "https://github.com/acme/app/pull/8", authorKind: "human", merged: false });
  await store.upsertPullRequest({ repo: "acme/app", number: 9, url: "https://github.com/acme/app/pull/9", authorKind: "bot", merged: true });
  const rows = await store.listPullRequests();
  assert.deepEqual(rows.map((row) => row.authorKind), ["agent", "human", "bot"]);
  assert.equal(rows[2]?.mergedAt === null, false);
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
