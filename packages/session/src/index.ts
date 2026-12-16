import { randomUUID } from "node:crypto";
import {
  defaultAgentId,
  repoPattern,
  type AuditEvent,
  type CreateSessionInput,
  type Principal,
  type Session,
  type SessionEvent,
  type SessionState,
  type TriggerSource,
} from "@agent-platform/api-types";
import { canRaise, decideClass, rankOf } from "@agent-platform/policy";

export interface SessionFilter {
  state?: SessionState;
  ownerId?: string;
}

export interface SessionStore {
  insertSession(session: Session): Promise<void>;
  updateState(id: string, state: SessionState, prUrl?: string): Promise<void>;
  getSession(id: string): Promise<Session | null>;
  listSessions(filter: SessionFilter): Promise<Session[]>;
  appendEvent(event: Omit<SessionEvent, "id" | "seq" | "createdAt"> & { seq?: number }): Promise<SessionEvent>;
  listEvents(sessionId: string, afterSeq: number): Promise<SessionEvent[]>;
  appendAudit(event: AuditEvent): Promise<void>;
  upsertPrincipal(input: { ssoSub?: string; slackUserId?: string; name: string; maxClass?: string; groups?: string[] }): Promise<Principal>;
  getPrincipalBySub(sub: string): Promise<Principal | null>;
  getPrincipalBySlack(slackUserId: string): Promise<Principal | null>;
  getPrincipal(id: string): Promise<Principal | null>;
  updateOwner(id: string, ownerId: string): Promise<void>;
  upsertServiceAccount(input: { name: string; maxClass: string }): Promise<Principal>;
  raiseClass(id: string, infoClass: string): Promise<void>;
}

export interface WorkflowStart {
  sessionId: string;
  repo: string;
  task: string;
  infoClass: string;
  trigger: TriggerSource;
  slackThread?: string;
}

export interface WorkflowStarter {
  start(input: WorkflowStart): Promise<{ workflowId: string }>;
}

export class InfoClassError extends Error {
  readonly status = 403;
  readonly guidance: string;
  constructor(guidance: string) {
    super(guidance);
    this.name = "InfoClassError";
    this.guidance = guidance;
  }
}

export class InputError extends Error {
  readonly status = 400;
  constructor(message: string) {
    super(message);
    this.name = "InputError";
  }
}

const secretPattern = /ghu_|ghp_|github_pat_|sk-ant-|AKIA|BEGIN [A-Z ]*PRIVATE/;

export function assertSessionInput(input: CreateSessionInput): void {
  const decision = decideClass(input.infoClass);
  if (!decision.allow) {
    throw new InfoClassError(decision.guidance);
  }
  if (!repoPattern.test(input.repo)) {
    throw new InputError("repo must be owner/name");
  }
  const task = input.task.trim();
  if (task.length < 1 || task.length > 8000) {
    throw new InputError("task length must be 1..8000");
  }
  if (secretPattern.test(task) || secretPattern.test(input.repo)) {
    throw new InputError("task or repo looks like a credential");
  }
}

export async function createSession(
  store: SessionStore,
  principal: Principal,
  input: CreateSessionInput,
  workflows: WorkflowStarter,
): Promise<Session> {
  assertSessionInput(input);
  const infoClass = input.infoClass.trim().toLowerCase();
  if (rankOf(principal.maxClass) < rankOf(infoClass)) {
    throw new InfoClassError(
      `Principal max class ${principal.maxClass} cannot open ${infoClass}. This request fails closed until an owner raises access.`,
    );
  }
  const id = randomUUID();
  const workflowId = `session-${id}`;
  const session: Session = {
    id,
    ownerId: principal.id,
    agentId: input.agentId ?? defaultAgentId,
    infoClassId: infoClass,
    state: "queued",
    triggerSource: input.triggerSource,
    repo: input.repo,
    task: input.task.trim(),
    baseBranch: input.baseBranch ?? "main",
    workflowId,
    slackThread: input.slackThread ?? null,
    prUrl: null,
    createdAt: new Date().toISOString(),
  };
  await store.insertSession(session);
  await store.appendEvent({ sessionId: id, kind: "state", payload: { state: "queued" } });
  await store.appendAudit({
    sessionId: id,
    principalId: principal.id,
    action: "session.create",
    decision: "allow",
    detail: { repo: input.repo, trigger: input.triggerSource, info_class: infoClass, agent_id: session.agentId },
  });
  const start: WorkflowStart = {
    sessionId: id,
    repo: session.repo,
    task: session.task,
    infoClass,
    trigger: input.triggerSource,
    slackThread: input.slackThread,
  };
  assertNoCredential(start);
  try {
    await workflows.start(start);
  } catch (err) {
    await store.updateState(id, "failed");
    await store.appendAudit({
      sessionId: id,
      principalId: principal.id,
      action: "session.start",
      decision: "error",
      detail: { error: "workflow_start_failed" },
    });
    throw err;
  }
  return session;
}

const terminalStates = new Set(["completed", "failed", "cancelled", "expired"]);

export async function takeoverSession(store: SessionStore, sessionId: string, nextOwner: Principal): Promise<Session> {
  const session = await store.getSession(sessionId);
  if (!session) throw new InputError("session not found");
  if (terminalStates.has(session.state)) throw new InputError("session is finished");
  if (nextOwner.kind !== "person") throw new InputError("only a person can take over a session");
  if (rankOf(nextOwner.maxClass) < rankOf(session.infoClassId)) {
    throw new InfoClassError("The new owner cannot hold this information class. The request fails closed.");
  }
  await store.updateOwner(sessionId, nextOwner.id);
  await store.appendEvent({ sessionId, kind: "takeover", payload: { ownerId: nextOwner.id } });
  await store.appendAudit({
    sessionId,
    principalId: nextOwner.id,
    action: "session.takeover",
    decision: "allow",
    detail: { owner_id: nextOwner.id },
  });
  const updated = await store.getSession(sessionId);
  if (!updated) throw new InputError("session not found");
  return updated;
}

export async function raiseSessionClass(store: SessionStore, sessionId: string, target: string, decidedBy: string): Promise<Session> {
  const session = await store.getSession(sessionId);
  if (!session) throw new InputError("session not found");
  const decision = canRaise(session.infoClassId, target);
  if (!decision.allow) throw new InfoClassError(decision.guidance);
  await store.raiseClass(sessionId, target.trim().toLowerCase());
  await store.appendAudit({
    sessionId,
    principalId: decidedBy,
    action: "session.class_raise",
    decision: "allow",
    detail: { from: session.infoClassId, to: target, connection_reset: true },
  });
  const updated = await store.getSession(sessionId);
  if (!updated) throw new InputError("session not found");
  return updated;
}

export function assertNoCredential(value: unknown): void {
  const raw = JSON.stringify(value);
  if (secretPattern.test(raw) || raw.includes("GITHUB_TOKEN") || raw.includes("ANTHROPIC_API_KEY")) {
    throw new InputError("workflow input contains credential material");
  }
}

export function createMemoryStore(): SessionStore {
  const principals: Principal[] = [];
  const sessions: Session[] = [];
  const events: SessionEvent[] = [];
  const audits: AuditEvent[] = [];
  let eventId = 1;
  return {
    async insertSession(session) {
      sessions.push(session);
    },
    async updateState(id, state, prUrl) {
      const session = sessions.find((item) => item.id === id);
      if (!session) throw new Error("session not found");
      session.state = state;
      if (prUrl) session.prUrl = prUrl;
    },
    async getSession(id) {
      return sessions.find((item) => item.id === id) ?? null;
    },
    async listSessions(filter) {
      return sessions.filter((item) => {
        if (filter.state && item.state !== filter.state) return false;
        if (filter.ownerId && item.ownerId !== filter.ownerId) return false;
        return true;
      });
    },
    async appendEvent(event) {
      const seq = events.filter((item) => item.sessionId === event.sessionId).reduce((max, item) => Math.max(max, item.seq), 0) + 1;
      const stored: SessionEvent = {
        id: eventId++,
        sessionId: event.sessionId,
        seq,
        kind: event.kind,
        payload: event.payload,
        createdAt: new Date().toISOString(),
      };
      events.push(stored);
      return stored;
    },
    async listEvents(sessionId, afterSeq) {
      return events.filter((item) => item.sessionId === sessionId && item.seq > afterSeq);
    },
    async appendAudit(event) {
      audits.push(event);
    },
    async upsertPrincipal(input) {
      const existing = principals.find((item) =>
        (input.ssoSub && item.ssoSub === input.ssoSub) || (input.slackUserId && item.slackUserId === input.slackUserId),
      );
      if (existing) return existing;
      const created: Principal = {
        id: randomUUID(),
        kind: "person",
        ssoSub: input.ssoSub ?? null,
        slackUserId: input.slackUserId ?? null,
        name: input.name,
        maxClass: input.maxClass ?? "internal",
        groups: input.groups ?? [],
      };
      principals.push(created);
      return created;
    },
    async getPrincipalBySub(sub) {
      return principals.find((item) => item.ssoSub === sub) ?? null;
    },
    async getPrincipalBySlack(slackUserId) {
      return principals.find((item) => item.slackUserId === slackUserId) ?? null;
    },
    async getPrincipal(id) {
      return principals.find((item) => item.id === id) ?? null;
    },
    async updateOwner(id, ownerId) {
      const session = sessions.find((item) => item.id === id);
      if (!session) throw new Error("session not found");
      session.ownerId = ownerId;
    },
    async upsertServiceAccount(input) {
      const existing = principals.find((item) => item.kind === "service_account" && item.name === input.name);
      if (existing) return existing;
      const created: Principal = {
        id: randomUUID(),
        kind: "service_account",
        ssoSub: null,
        slackUserId: null,
        name: input.name,
        maxClass: input.maxClass,
      };
      principals.push(created);
      return created;
    },
    async raiseClass(id, infoClass) {
      const session = sessions.find((item) => item.id === id);
      if (!session) throw new Error("session not found");
      if (rankOf(infoClass) <= rankOf(session.infoClassId)) throw new Error("downgrade refused");
      session.infoClassId = infoClass;
    },
  };
}

export function auditsOf(store: SessionStore): AuditEvent[] {
  const memory = store as SessionStore & { __audits?: AuditEvent[] };
  return memory.__audits ?? [];
}
