import { actor, errorResponse, getStore, signalWorkflow } from "@/lib/platform";
import { forwardDecision } from "@/lib/proxy-grant";
import { raiseSessionClass } from "@agent-platform/session";

export const runtime = "nodejs";

export async function POST(request: Request) {
  try {
    const principal = await actor(request);
    const body = (await request.json()) as {
      approvalId?: string;
      sessionId?: string;
      status?: string;
      kind?: string;
      targetClass?: string;
    };
    if (body.status !== "approved" && body.status !== "denied") {
      return Response.json({ error: "status must be approved or denied" }, { status: 400 });
    }
    if (!body.approvalId || !body.sessionId) return Response.json({ error: "approval and session are required" }, { status: 400 });
    const store = await getStore();
    const session = await store.getSession(body.sessionId);
    if (!session) return Response.json({ error: "session not found" }, { status: 404 });
    let generation = "";
    const proxyBase = process.env.EGRESS_PROXY_URL ?? "";
    if (proxyBase && (body.kind ?? "egress") === "egress") {
      const decided = await forwardDecision({
        proxyBase,
        token: process.env.INTERNAL_API_TOKEN ?? "",
        approvalId: body.approvalId,
        status: body.status,
        decidedBy: principal.id,
      });
      generation = decided.generation;
    }
    if (body.status === "approved" && body.kind === "class_raise" && body.targetClass) {
      await raiseSessionClass(store, session.id, body.targetClass, principal.id);
    }
    await store.appendEvent({
      sessionId: session.id,
      kind: "approval_decision",
      payload: {
        id: body.approvalId,
        status: body.status,
        decidedBy: principal.id,
        generation,
        agentReasonUsedForRisk: false,
      },
    });
    if (body.status === "approved") await store.updateState(session.id, "running");
    if (body.status === "denied") await store.updateState(session.id, "running");
    try {
      await signalWorkflow(session.workflowId, "approval_decided", JSON.stringify({ id: body.approvalId, status: body.status }));
    } catch (err) {
      console.error(err);
    }
    return Response.json({ id: body.approvalId, status: body.status, generation });
  } catch (err) {
    return errorResponse(err);
  }
}
