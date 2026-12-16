import { canViewSession } from "@agent-platform/policy";
import { actor, errorResponse, getStore } from "@/lib/platform";
import { kubectlExecArgs, runArgv, runTerminalCommand } from "@agent-platform/terminal";

export const runtime = "nodejs";

export async function POST(request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const principal = await actor(request);
    const { id } = await context.params;
    const store = await getStore();
    const session = await store.getSession(id);
    if (!session) return Response.json({ error: "not_found" }, { status: 404 });
    const body = (await request.json()) as { command?: string };
    const result = await runTerminalCommand({
      sessionId: id,
      command: body.command ?? "",
      infoClass: session.infoClassId,
      canView: canViewSession(session.infoClassId, principal),
      async exec(sessionId, command) {
        if (process.env.KUBE_EXEC === "1") {
          return runArgv(kubectlExecArgs(sessionId, process.env.SANDBOX_NAMESPACE ?? "sandboxes", command));
        }
        return `$ ${command}`;
      },
      async audit(action, detail) {
        await store.appendAudit({ sessionId: id, principalId: principal.id, action, decision: "allow", detail });
      },
    });
    return Response.json(result);
  } catch (err) {
    return errorResponse(err);
  }
}
