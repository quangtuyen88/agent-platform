import assert from "node:assert/strict";
import test from "node:test";
import { costPerMergedPr, parsePrometheusScalar, prKpi, prsByDay, queryPrometheus, sessionKpi, weeklyUsage } from "./index.ts";

const now = new Date("2026-12-16T00:00:00Z");

test("session kpi splits people from automation over 30 days", () => {
  const kpi = sessionKpi([
    { triggerSource: "web", principalKind: "person", createdAt: "2026-12-10T00:00:00Z", userId: "ada", engineer: true },
    { triggerSource: "event", principalKind: "service_account", createdAt: "2026-12-11T00:00:00Z", userId: "sa", engineer: false },
    { triggerSource: "slack", principalKind: "person", createdAt: "2026-01-01T00:00:00Z", userId: "old", engineer: true },
  ], now);
  assert.deepEqual(kpi, { human: 1, automatic: 1, users: 2, engineers: 1 });
});

test("pr kpi compares this week with the previous week", async () => {
  const kpi = prKpi([
    { authorKind: "agent", createdAt: "2026-12-14T00:00:00Z", mergedAt: "2026-12-15T00:00:00Z" },
    { authorKind: "human", createdAt: "2026-12-14T00:00:00Z", mergedAt: null },
    { authorKind: "agent", createdAt: "2026-12-02T00:00:00Z", mergedAt: "2026-12-03T00:00:00Z" },
  ], now);
  assert.equal(kpi.agentCreated, 1);
  assert.equal(kpi.agentShare, 0.5);
  assert.equal(kpi.createdDelta, 0);
  const days = prsByDay([
    { authorKind: "agent", createdAt: "2026-12-14T00:00:00Z", mergedAt: null },
    { authorKind: "bot", createdAt: "2026-12-14T00:00:00Z", mergedAt: null },
  ]);
  assert.deepEqual(days["2026-12-14"], { agent: 1, human: 0, bot: 1 });
  assert.equal(costPerMergedPr([{ inputTokens: 100, outputTokens: 50, route: "local" }], 1), 150);
  assert.equal(costPerMergedPr([], 0), null);
  const weekly = weeklyUsage({
    sessions: [
      { triggerSource: "schedule", principalKind: "service_account", createdAt: "2026-12-14T00:00:00Z", userId: "sa", engineer: false },
      { triggerSource: "web", principalKind: "person", createdAt: "2026-01-01T00:00:00Z", userId: "old", engineer: true },
    ],
    pullRequests: [
      { authorKind: "agent", createdAt: "2026-12-14T00:00:00Z", mergedAt: "2026-12-15T00:00:00Z" },
      { authorKind: "human", createdAt: "2026-11-01T00:00:00Z", mergedAt: null },
    ],
    tokens: 42,
    now,
  });
  assert.equal(weekly.automaticSessions, 1);
  assert.equal(weekly.humanSessions, 0);
  assert.equal(weekly.pullRequests, 1);
  assert.equal(weekly.merged, 1);
  assert.equal(weekly.tokens, 42);
  assert.equal(parsePrometheusScalar({ data: { result: [{ value: [1, "15"] }] } }), 15);
  let seen = "";
  const tokens = await queryPrometheus("http://prometheus.local", "sum(agent_platform_llm_tokens_total)", async (url) => {
    seen = String(url);
    return new Response(JSON.stringify({ data: { result: [{ value: [1, "15"] }] } }), { status: 200 });
  });
  assert.equal(tokens, 15);
  assert.match(seen, /sum\(agent_platform_llm_tokens_total\)/);
});
