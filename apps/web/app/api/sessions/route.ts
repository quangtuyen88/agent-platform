import { errorResponse, getStore, openSession, actor } from "@/lib/platform";

export const runtime = "nodejs";

export async function GET(request: Request) {
  try {
    const principal = await actor(request);
    const url = new URL(request.url);
    const state = url.searchParams.get("state") ?? undefined;
    const sessions = await (await getStore()).listSessions({
      ownerId: principal.id,
      state: state as never,
    });
    return Response.json({ sessions });
  } catch (err) {
    return errorResponse(err);
  }
}

export async function POST(request: Request) {
  try {
    const body = (await request.json()) as {
      repo?: string;
      task?: string;
      infoClass?: string;
      triggerSource?: "web" | "slack";
      slackThread?: string;
    };
    const session = await openSession(request, body);
    return Response.json(session, { status: 201 });
  } catch (err) {
    return errorResponse(err);
  }
}
