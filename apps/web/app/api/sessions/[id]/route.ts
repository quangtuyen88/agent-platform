import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    const session = await (await getStore()).getSession(id);
    if (!session || session.ownerId !== principal.id) {
      return Response.json({ error: "not_found" }, { status: 404 });
    }
    return Response.json(session);
  } catch (err) {
    return errorResponse(err);
  }
}
