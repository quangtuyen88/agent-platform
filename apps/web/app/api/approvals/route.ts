import { canRaise, riskStatus } from "@agent-platform/policy";
import { actor, errorResponse, getStore } from "@/lib/platform";
import { openEgressRequest } from "@/lib/proxy-grant";

export const runtime = "nodejs";

export async function POST(request: Request) {
  try {
    const principal = await actor(request);
    const body = (await request.json()) as {
      sessionId?: string;
      kind?: string;
      host?: string;
      port?: number;
      targetClass?: string;
      agentReason?: string;
    };
    const store = await getStore();
    const session = await store.getSession(body.sessionId ?? "");
    if (!session) return Response.json({ error: "session not found" }, { status: 404 });
    const status = riskStatus(body.kind ?? "", body.host ?? "", body.port ?? 0);
    if (body.kind === "class_raise") {
      const raise = canRaise(session.infoClassId, body.targetClass ?? "");
      if (!raise.allow && status === "pending") {
        return Response.json({ error: raise.reason, guidance: raise.guidance }, { status: 409 });
      }
    }
    if (status !== "pending" && body.kind !== "class_raise") {
      return Response.json({ error: "invalid approval" }, { status: 400 });
    }
    let approvalId = crypto.randomUUID();
    const proxyBase = process.env.EGRESS_PROXY_URL ?? "";
    if (proxyBase && (body.kind ?? "egress") === "egress") {
      const opened = await openEgressRequest({
        proxyBase,
        token: process.env.INTERNAL_API_TOKEN ?? "",
        sessionId: session.id,
        host: body.host ?? "",
        port: body.port ?? 443,
        method: "GET",
        pathPrefix: "/",
        agentReason: body.agentReason ?? "",
      });
      approvalId = opened.id;
    }
    await store.appendEvent({
      sessionId: session.id,
      kind: "approval_request",
      payload: {
        id: approvalId,
        status: "pending",
        kind: body.kind,
        host: body.host ?? null,
        port: body.port ?? null,
        targetClass: body.targetClass ?? null,
        agentReason: body.agentReason ?? "",
        reasonUsedForRisk: false,
        requestedBy: principal.id,
      },
    });
    await store.updateState(session.id, "waiting_approval");
    return Response.json({ id: approvalId, status: "pending", reasonUsedForRisk: false, agentReason: body.agentReason ?? "" }, { status: 202 });
  } catch (err) {
    return errorResponse(err);
  }
}
