import { queryPrometheus, sessionKpi, weeklyUsage, type KpiPullRequest, type KpiSession } from "@agent-platform/kpi";
import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request) {
  try {
    await actor(request);
    const store = await getStore();
    const sessions = await store.listSessions({});
    const stored = await store.listPullRequests();
    const rows: KpiSession[] = sessions.map((session) => ({
      triggerSource: session.triggerSource,
      principalKind: session.triggerSource === "schedule" || session.triggerSource === "event" ? "service_account" : "person",
      createdAt: session.createdAt,
      userId: session.ownerId,
      engineer: true,
    }));
    const prs: KpiPullRequest[] = stored.map((row) => ({
      authorKind: row.authorKind,
      createdAt: row.createdAt,
      mergedAt: row.mergedAt,
    }));
    const tokens = process.env.PROMETHEUS_URL
      ? (await queryPrometheus(process.env.PROMETHEUS_URL, "sum(agent_platform_llm_tokens_total)")) ?? 0
      : 0;
    return Response.json({
      weekly: weeklyUsage({ sessions: rows, pullRequests: prs, tokens, now: new Date() }),
      sessions: sessionKpi(rows, new Date()),
    });
  } catch (err) {
    return errorResponse(err);
  }
}
