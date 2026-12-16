import { Pool } from "pg";
import { createRemoteJWKSet, jwtVerify } from "jose";
import { Client, Connection } from "@temporalio/client";
import { PgStore, migrate } from "@agent-platform/db";
import { decideClass } from "@agent-platform/policy";
import {
  InfoClassError,
  InputError,
  createSession,
  type SessionStore,
  type WorkflowStarter,
} from "@agent-platform/session";
import type { Principal, SessionState } from "@agent-platform/api-types";

let store: SessionStore | undefined;
let pool: Pool | undefined;
let temporal: Client | undefined;

export async function getStore(): Promise<SessionStore> {
  if (!process.env.DATABASE_URL) {
    throw new Error("DATABASE_URL is required");
  }
  if (!pool) {
    pool = new Pool({ connectionString: process.env.DATABASE_URL });
    if (process.env.MIGRATE_ON_START !== "0") await migrate(pool);
  }
  if (!store) store = new PgStore(pool);
  return store;
}

async function temporalClient(): Promise<Client> {
  if (!temporal) {
    const connection = await Connection.connect({
      address: process.env.TEMPORAL_ADDRESS ?? "127.0.0.1:7233",
      connectTimeout: "2s",
    });
    temporal = new Client({ connection, namespace: process.env.TEMPORAL_NAMESPACE ?? "default" });
  }
  return temporal;
}

export function starter(): WorkflowStarter {
  return {
    async start(input) {
      const client = await temporalClient();
      const workflowId = `session-${input.sessionId}`;
      await client.workflow.start("SessionWorkflow", {
        taskQueue: process.env.TEMPORAL_TASK_QUEUE ?? "sessions",
        workflowId,
        args: [input],
      });
      return { workflowId };
    },
  };
}

export async function signalWorkflow(workflowId: string, name: string, payload?: string): Promise<void> {
  const client = await temporalClient();
  const handle = client.workflow.getHandle(workflowId);
  if (payload === undefined) await handle.signal(name);
  else await handle.signal(name, payload);
}

export async function actor(request: Request): Promise<Principal> {
  const db = await getStore();
  const header = request.headers.get("authorization") ?? "";
  const internal = process.env.INTERNAL_API_TOKEN ?? "";
  if (internal && header === `Bearer ${internal}`) {
    const slack = request.headers.get("x-actor-slack");
    const sub = request.headers.get("x-actor-sub");
    if (slack) return db.upsertPrincipal({ slackUserId: slack, name: slack });
    if (sub) return db.upsertPrincipal({ ssoSub: sub, name: sub });
    throw Object.assign(new Error("internal calls must name an actor"), { status: 400 });
  }
  if (process.env.DEV_AUTH === "1" && process.env.NODE_ENV !== "production") {
    const devUser = request.headers.get("x-dev-user");
    if (devUser) return db.upsertPrincipal({ ssoSub: devUser, name: devUser });
  }
  const cookie = readCookie(request, "ap_id_token");
  if (!cookie) throw Object.assign(new Error("sign in required"), { status: 401 });
  const issuer = process.env.OIDC_ISSUER;
  if (!issuer) throw Object.assign(new Error("OIDC_ISSUER is required"), { status: 500 });
  const jwks = createRemoteJWKSet(new URL(`${issuer.replace(/\/$/, "")}/jwks`));
  const { payload } = await jwtVerify(cookie, jwks, { issuer, audience: "web" });
  const sub = String(payload.sub ?? "");
  if (!sub) throw Object.assign(new Error("token has no subject"), { status: 401 });
  const name = typeof payload.name === "string" ? payload.name : sub;
  return db.upsertPrincipal({ ssoSub: sub, name });
}

export async function openSession(request: Request, body: {
  repo?: string;
  task?: string;
  infoClass?: string;
  triggerSource?: "web" | "slack";
  slackThread?: string;
}) {
  const principal = await actor(request);
  const decision = decideClass(body.infoClass);
  if (!decision.allow) throw new InfoClassError(decision.guidance);
  return createSession(
    await getStore(),
    principal,
    {
      repo: body.repo ?? "",
      task: body.task ?? "",
      infoClass: body.infoClass ?? "",
      triggerSource: body.triggerSource ?? "web",
      slackThread: body.slackThread,
    },
    starter(),
  );
}

export function errorResponse(err: unknown): Response {
  if (err instanceof InfoClassError) {
    return Response.json({ error: "info_class_disabled", guidance: err.guidance }, { status: 403 });
  }
  if (err instanceof InputError) return Response.json({ error: err.message }, { status: 400 });
  const status = typeof err === "object" && err && "status" in err ? Number((err as { status: number }).status) : 500;
  const message = err instanceof Error ? err.message : "error";
  if (status >= 500) console.error(err);
  return Response.json({ error: status >= 500 ? "internal_error" : message }, { status: status || 500 });
}

export function internalOk(request: Request): boolean {
  const token = process.env.INTERNAL_API_TOKEN ?? "";
  return token !== "" && request.headers.get("authorization") === `Bearer ${token}`;
}

export function isState(value: string): value is SessionState {
  return [
    "queued",
    "provisioning",
    "running",
    "waiting_approval",
    "completed",
    "failed",
    "cancelled",
    "expired",
  ].includes(value);
}

function readCookie(request: Request, name: string): string | null {
  const header = request.headers.get("cookie") ?? "";
  for (const part of header.split(";")) {
    const [key, ...rest] = part.trim().split("=");
    if (key === name) return decodeURIComponent(rest.join("="));
  }
  return null;
}
