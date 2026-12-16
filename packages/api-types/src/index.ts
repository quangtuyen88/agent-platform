export const sessionStates = [
  "queued",
  "provisioning",
  "running",
  "waiting_approval",
  "completed",
  "failed",
  "cancelled",
  "expired",
] as const;

export type SessionState = (typeof sessionStates)[number];

export type TriggerSource = "slack" | "web" | "schedule" | "event";

export interface Principal {
  id: string;
  kind: "person" | "service_account";
  ssoSub: string | null;
  slackUserId: string | null;
  name: string;
  maxClass: string;
  groups?: string[];
}

export interface Session {
  id: string;
  ownerId: string;
  agentId: string;
  infoClassId: string;
  state: SessionState;
  triggerSource: TriggerSource;
  repo: string;
  task: string;
  baseBranch: string;
  workflowId: string;
  slackThread: string | null;
  prUrl: string | null;
  createdAt: string;
}

export interface SessionEvent {
  id: number;
  sessionId: string;
  seq: number;
  kind: string;
  payload: Record<string, unknown>;
  createdAt: string;
}

export interface AuditEvent {
  sessionId?: string;
  principalId?: string;
  action: string;
  decision?: string;
  detail: Record<string, unknown>;
}

export interface CreateSessionInput {
  repo: string;
  task: string;
  infoClass: string;
  triggerSource: TriggerSource;
  slackThread?: string;
  baseBranch?: string;
  agentId?: string;
}

export interface SessionResult {
  status: "completed" | "failed" | "cancelled";
  prUrl?: string;
}

export const defaultAgentId = "44444444-4444-4444-8444-444444444444";

export const repoPattern = /^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/;
