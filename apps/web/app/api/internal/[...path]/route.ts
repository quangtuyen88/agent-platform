import { decideClass, routeModel } from "@agent-platform/policy";
import { openTriggeredSession } from "@agent-platform/session";
import { errorResponse, getStore, internalOk, isState, starter } from "@/lib/platform";

export const runtime = "nodejs";

export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) {
  if (!internalOk(request)) return Response.json({ error: "unauthorized" }, { status: 401 });
  const { path } = await context.params;
  try {
    const store = await getStore();
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    if (path[0] === "audit") {
      await store.appendAudit({
        sessionId: stringField(body.sessionId),
        principalId: stringField(body.principalId),
        action: String(body.action ?? "unknown"),
        decision: stringField(body.decision),
        detail: (body.detail as Record<string, unknown>) ?? {},
      });
      return Response.json({ ok: true });
    }
    if (path[0] === "egress" && path[1] === "authorize") {
      return authorize(store, body);
    }
    if (path[0] === "credentials" && path[1] === "resolve") {
      return resolve(store, body);
    }
    if (path[0] === "sessions" && path[2] === "state") {
      const state = String(body.state ?? "");
      if (!isState(state)) return Response.json({ error: "bad state" }, { status: 400 });
      await store.updateState(path[1], state, stringField(body.prUrl));
      await store.appendEvent({ sessionId: path[1], kind: "state", payload: { state, prUrl: body.prUrl ?? null } });
      return Response.json({ ok: true });
    }
    if (path[0] === "sessions" && path[2] === "events") {
      await store.appendEvent({
        sessionId: path[1],
        kind: String(body.kind ?? "note"),
        payload: (body.payload as Record<string, unknown>) ?? {},
      });
      return Response.json({ ok: true });
    }
    if (path[0] === "sessions" && path[2] === "approval") {
      await store.appendEvent({ sessionId: path[1] ?? "", kind: "approval", payload: body });
      await store.appendAudit({ sessionId: path[1], action: "approval.apply", decision: "allow", detail: body });
      return Response.json({ ok: true });
    }
    if (path[0] === "sessions" && path[2] === "owner") {
      await store.updateOwner(path[1] ?? "", String(body.ownerId ?? ""));
      await store.appendEvent({ sessionId: path[1] ?? "", kind: "takeover", payload: { ownerId: body.ownerId ?? null } });
      return Response.json({ ok: true });
    }
    if (path[0] === "sessions" && path[1] === "open") {
      const session = await openTriggeredSession(
        store,
        {
          principalName: String(body.principalName ?? ""),
          agentName: String(body.agentName ?? ""),
          repo: String(body.repo ?? ""),
          task: String(body.task ?? ""),
          infoClass: String(body.infoClass ?? "internal"),
          triggerSource: body.triggerSource === "schedule" ? "schedule" : "event",
        },
        starter(),
      );
      return Response.json({ id: session.id }, { status: 201 });
    }
    if (path[0] === "pull-requests") {
      const author = body.authorKind;
      if (author !== "agent" && author !== "human" && author !== "bot") {
        return Response.json({ error: "bad author" }, { status: 400 });
      }
      const row = await store.upsertPullRequest({
        repo: String(body.repo ?? ""),
        number: Number(body.number ?? 0),
        url: String(body.url ?? ""),
        authorKind: author,
        merged: body.merged === true,
      });
      return Response.json(row);
    }
    if (path[0] === "sessions" && path[2] === "mirror") {
      const prUrl = stringField(body.prUrl);
      if (prUrl) await store.updateState(path[1], "running", prUrl);
      await store.appendEvent({
        sessionId: path[1],
        kind: "pull_request",
        payload: { prUrl: prUrl ?? null, slackThread: body.slackThread ?? null },
      });
      const slack = process.env.SLACK_GATEWAY_URL;
      const thread = typeof body.slackThread === "string" ? body.slackThread : "";
      if (slack && thread && prUrl) {
        const [channel, threadTs] = thread.split(":");
        await fetch(`${slack.replace(/\/$/, "")}/internal/notify`, {
          method: "POST",
          headers: {
            "content-type": "application/json",
            authorization: request.headers.get("authorization") ?? "",
          },
          body: JSON.stringify({ channel, threadTs, text: `Pull request: ${prUrl}` }),
        });
      }
      return Response.json({ ok: true });
    }
    return Response.json({ error: "not_found" }, { status: 404 });
  } catch (err) {
    return errorResponse(err);
  }
}

async function authorize(
  store: Awaited<ReturnType<typeof getStore>>,
  body: Record<string, unknown>,
) {
  const session = await store.getSession(String(body.session_id ?? ""));
  if (!session) {
    return Response.json({ allow: false, reason: "session_not_found", guidance: "Unknown session.", info_class: "" }, { status: 404 });
  }
  const decision = decideClass(session.infoClassId);
  if (!decision.allow) {
    return Response.json(
      { allow: false, info_class: session.infoClassId, reason: decision.reason, guidance: decision.guidance, principal_id: session.ownerId },
      { status: 403 },
    );
  }
  const host = String(body.host ?? "");
  if ((host === "api.anthropic.com" || host === "api.openai.com") && routeModel(session.infoClassId, "claude-sonnet").route !== "external-approved") {
    return Response.json(
      {
        allow: false,
        info_class: session.infoClassId,
        reason: "external_model_blocked",
        guidance: "Confidential sessions cannot call an external model API.",
        principal_id: session.ownerId,
      },
      { status: 403 },
    );
  }
  const principal = await store.getPrincipal(session.ownerId);
  const scheme = host === "api.anthropic.com" ? anthropicScheme() : githubScheme(principal?.kind);
  const secretRefValue = scheme === "github-installation-token"
    ? `installation:${process.env.GITHUB_INSTALLATION_ID ?? "0"}:${session.repo}`
    : scheme.startsWith("mock") ? "" : secretRef(host, session.ownerId);
  return Response.json({
    allow: true,
    info_class: session.infoClassId,
    principal_id: session.ownerId,
    scheme,
    secret_ref: secretRefValue,
    reason: "class_enabled",
    guidance: "",
  });
}

function resolve(store: Awaited<ReturnType<typeof getStore>>, body: Record<string, unknown>) {
  void store;
  const host = String(body.host ?? "");
  return Response.json({
    principal_id: String(body.principal_id ?? ""),
    info_class: "internal",
    credentials: [
      {
        host,
        scheme: host === "api.anthropic.com" ? anthropicScheme() : githubScheme(),
        secret_ref: secretRef(host, String(body.principal_id ?? "")),
      },
    ],
    note: "Secret values stay in the credential proxy. This response is refs only.",
  });
}

function githubScheme(kind?: string): string {
  if (process.env.GITHUB_APP_MODE === "mock") return "mock-github";
  return kind === "service_account" ? "github-installation-token" : "github-user-token";
}

function anthropicScheme(): string {
  return process.env.ANTHROPIC_KEY_MODE === "mock" ? "mock-anthropic" : "anthropic-api-key";
}

function secretRef(host: string, principalId: string): string {
  if (host === "api.anthropic.com") return process.env.ANTHROPIC_SECRET_REF ?? "aws:agent-platform/anthropic-api-key";
  return process.env.GITHUB_REFRESH_SECRET_REF ?? `aws:agent-platform/principals/${principalId}/github-refresh`;
}

function stringField(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}
