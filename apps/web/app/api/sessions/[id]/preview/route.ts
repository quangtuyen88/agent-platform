import { canViewSession } from "@agent-platform/policy";
import { actor, errorResponse, getStore } from "@/lib/platform";
import { proxyPreview } from "@agent-platform/preview";

export const runtime = "nodejs";

export async function GET(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    const store = await getStore();
    const session = await store.getSession(id);
    if (!session || !canViewSession(session.infoClassId, principal)) {
      return Response.json({ error: "not_found" }, { status: 404 });
    }
    const path = new URL(request.url).searchParams.get("path") ?? "/";
    const base = process.env.PREVIEW_UPSTREAM ?? "";
    if (!base) return Response.json({ error: "preview upstream is not configured", path }, { status: 409 });
    const result = await proxyPreview({ baseUrl: base, path });
    return new Response(result.body, { status: result.status, headers: { "content-type": "text/html; charset=utf-8" } });
  } catch (err) {
    return errorResponse(err);
  }
}
