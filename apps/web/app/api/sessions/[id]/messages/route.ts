import { actor, errorResponse, getStore, signalWorkflow } from "@/lib/platform";

export const runtime = "nodejs";

export async function POST(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    const store = await getStore();
    const session = await store.getSession(id);
    if (!session || session.ownerId !== principal.id) return Response.json({ error: "not_found" }, { status: 404 });
    const body = (await request.json()) as { message?: string };
    const message = (body.message ?? "").trim();
    if (!message) return Response.json({ error: "message is required" }, { status: 400 });
    await store.appendEvent({ sessionId: id, kind: "user_message", payload: { message } });
    await signalWorkflow(session.workflowId, "user_message", message);
    return Response.json({ ok: true });
  } catch (err) {
    return errorResponse(err);
  }
}
