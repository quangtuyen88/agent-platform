import { validateIntegration } from "@agent-platform/session";
import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request) {
  try {
    const principal = await actor(request);
    return Response.json({ integrations: await (await getStore()).listIntegrations(principal.id) });
  } catch (err) {
    return errorResponse(err);
  }
}

export async function POST(request: Request) {
  try {
    const principal = await actor(request);
    const body = (await request.json()) as { provider?: string; scope?: string; secretRef?: string };
    const validated = validateIntegration({
      provider: body.provider ?? "",
      scope: body.scope ?? "",
      secretRef: body.secretRef ?? "",
    });
    const row = await (await getStore()).saveIntegration({ ...validated, principalId: principal.id });
    return Response.json(row, { status: 201 });
  } catch (err) {
    return errorResponse(err);
  }
}
