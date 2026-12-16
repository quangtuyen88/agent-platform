import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function DELETE(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    await (await getStore()).deleteIntegration(id, principal.id);
    return Response.json({ ok: true });
  } catch (err) {
    return errorResponse(err);
  }
}
