import { actor, errorResponse, getStore, signalWorkflow } from "@/lib/platform";
import { takeoverSession } from "@agent-platform/session";

export const runtime = "nodejs";

export async function POST(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    const session = await takeoverSession(await getStore(), id, principal);
    try {
      await signalWorkflow(session.workflowId, "takeover", principal.id);
    } catch (err) {
      console.error("takeover signal failed", err);
    }
    return Response.json(session);
  } catch (err) {
    return errorResponse(err);
  }
}
