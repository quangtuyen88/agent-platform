import { validateUseCase } from "@agent-platform/usecase-builder";
import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request) {
  try {
    const principal = await actor(request);
    return Response.json({ useCases: await (await getStore()).listUseCases(principal.id) });
  } catch (err) {
    return errorResponse(err);
  }
}

export async function POST(request: Request) {
  try {
    const principal = await actor(request);
    const body = (await request.json()) as { document?: string };
    const document = body.document ?? "";
    const parsed = validateUseCase(document);
    const engine = process.env.TRIGGER_ENGINE_URL;
    if (engine && parsed.filter) {
      const response = await fetch(`${engine.replace(/\/$/, "")}/v1/triggers/test`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ cel: parsed.filter, event: {} }),
      });
      if (!response.ok) {
        return Response.json({ error: (await response.text()) || "cel filter was rejected" }, { status: 400 });
      }
    }
    const saved = await (await getStore()).saveUseCase({ ownerId: principal.id, name: parsed.name, document });
    return Response.json(saved, { status: 201 });
  } catch (err) {
    const message = err instanceof Error ? err.message : "invalid use case";
    if (message.includes("required") || message.includes("CEL") || message.includes("cron") || message.includes("secret")) {
      return Response.json({ error: message }, { status: 400 });
    }
    return errorResponse(err);
  }
}
