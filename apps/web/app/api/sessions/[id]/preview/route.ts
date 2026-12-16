import { canViewSession } from "@agent-platform/policy";
import { actor, errorResponse, getStore } from "@/lib/platform";
import { proxyPreview, sandboxPreviewBase } from "@agent-platform/preview";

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
    const port = Number(process.env.PREVIEW_PORT ?? "3000");
    const namespace = process.env.SANDBOX_NAMESPACE ?? "sandboxes";
    const base = process.env.PREVIEW_UPSTREAM || sandboxPreviewBase(id, namespace, Number.isFinite(port) ? port : 3000);
    try {
      const result = await proxyPreview({ baseUrl: base, path });
      return new Response(result.body, { status: result.status, headers: { "content-type": "text/html; charset=utf-8" } });
    } catch (err) {
      const status = typeof err === "object" && err && "status" in err ? Number((err as { status: number }).status) : 0;
      if (status === 400) return errorResponse(err);
      return Response.json({ error: "preview upstream unreachable", upstream: base }, { status: 502 });
    }
  } catch (err) {
    return errorResponse(err);
  }
}
