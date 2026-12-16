import { prKpi, prsByDay, sessionKpi, type KpiPullRequest, type KpiSession } from "@agent-platform/kpi";
import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request) {
  try {
    await actor(request);
    const store = await getStore();
    const sessions = await store.listSessions({});
    const rows: KpiSession[] = sessions.map((session) => ({
      triggerSource: session.triggerSource,
      principalKind: session.triggerSource === "schedule" || session.triggerSource === "event" ? "service_account" : "person",
      createdAt: session.createdAt,
      userId: session.ownerId,
      engineer: true,
    }));
    const prs: KpiPullRequest[] = sessions.filter((session) => session.prUrl).map((session) => ({
      authorKind: "agent",
      createdAt: session.createdAt,
      mergedAt: null,
    }));
    const now = new Date();
    return Response.json({
      sessions: sessionKpi(rows, now),
      pullRequests: prKpi(prs, now),
      byDay: prsByDay(prs),
    });
  } catch (err) {
    return errorResponse(err);
  }
}
