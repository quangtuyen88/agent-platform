import { costPerMergedPr, prKpi, prsByDay, queryPrometheus, sessionKpi, weeklyUsage, type KpiPullRequest, type KpiSession } from "@agent-platform/kpi";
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
    const now = new Date();
    const tokens = process.env.PROMETHEUS_URL
      ? (await queryPrometheus(process.env.PROMETHEUS_URL, "sum(agent_platform_llm_tokens_total)")) ?? 0
      : 0;
    const mergedAgent = prs.filter((row) => row.authorKind === "agent" && row.mergedAt).length;
    return Response.json({
      sessions: sessionKpi(rows, now),
      pullRequests: prKpi(prs, now),
      byDay: prsByDay(prs),
      tokens,
      costPerMergedPr: costPerMergedPr([{ inputTokens: tokens, outputTokens: 0, route: "prometheus" }], mergedAgent),
      weekly: weeklyUsage({ sessions: rows, pullRequests: prs, tokens, now }),
    });
  } catch (err) {
    return errorResponse(err);
  }
}
