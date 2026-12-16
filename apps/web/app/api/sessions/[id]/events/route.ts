import { actor, errorResponse, getStore } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    const store = await getStore();
    const session = await store.getSession(id);
    if (!session || session.ownerId !== principal.id) {
      return Response.json({ error: "not_found" }, { status: 404 });
    }
    const after = Number(new URL(request.url).searchParams.get("seq") ?? "0");
    const encoder = new TextEncoder();
    const stream = new ReadableStream({
      async start(controller) {
        let seq = Number.isFinite(after) ? after : 0;
        const started = Date.now();
        while (Date.now() - started < 25000) {
          const events = await store.listEvents(id, seq);
          for (const event of events) {
            controller.enqueue(encoder.encode(`id: ${event.seq}\ndata: ${JSON.stringify(event)}\n\n`));
            seq = event.seq;
          }
          await new Promise((resolve) => setTimeout(resolve, 1000));
        }
        controller.close();
      },
    });
    return new Response(stream, {
      headers: {
        "content-type": "text/event-stream",
        "cache-control": "no-cache",
        connection: "keep-alive",
      },
    });
  } catch (err) {
    return errorResponse(err);
  }
}
