export interface WorkspaceRef {
  name: string;
  namespace: string;
}

export interface RunResult {
  prUrl?: string;
  status?: "completed" | "waiting_approval";
}

const api = () => process.env.API_BASE_URL ?? "http://127.0.0.1:3000";
const launcher = () => process.env.LAUNCHER_BASE_URL ?? "http://127.0.0.1:8082";
const proxy = () => process.env.EGRESS_BASE_URL ?? "http://127.0.0.1:8080";
const token = () => process.env.INTERNAL_API_TOKEN ?? "";

async function internal(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  headers.set("Authorization", `Bearer ${token()}`);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  return fetch(path, { ...init, headers });
}

export async function recordState(sessionId: string, state: string, prUrl?: string): Promise<void> {
  const response = await internal(`${api()}/internal/sessions/${sessionId}/state`, {
    method: "POST",
    body: JSON.stringify({ state, prUrl }),
  });
  if (!response.ok) throw new Error(`recordState ${response.status}`);
}

export async function audit(sessionId: string, action: string, decision: string): Promise<void> {
  const response = await internal(`${api()}/internal/audit`, {
    method: "POST",
    body: JSON.stringify({ sessionId, action, decision, detail: {} }),
  });
  if (!response.ok) throw new Error(`audit ${response.status}`);
}

export async function createWorkspace(input: {
  sessionId: string;
  repo: string;
  task: string;
  infoClass: string;
}): Promise<WorkspaceRef> {
  const response = await internal(`${launcher()}/v1/sandboxes`, {
    method: "POST",
    body: JSON.stringify({
      sessionId: input.sessionId,
      repo: input.repo,
      task: input.task,
      infoClass: input.infoClass,
    }),
  });
  if (!response.ok) throw new Error(`createWorkspace ${response.status}`);
  const body = (await response.json()) as WorkspaceRef;
  return { name: body.name, namespace: body.namespace };
}

export async function runAgent(workspace: WorkspaceRef, input: { sessionId: string }): Promise<RunResult> {
  const deadline = Date.now() + 25 * 60 * 1000;
  while (Date.now() < deadline) {
    const response = await internal(`${proxy()}/internal/artifacts?session_id=${input.sessionId}`);
    if (response.status === 200) {
      const body = (await response.json()) as { pr_url?: string };
      if (body.pr_url) return { prUrl: body.pr_url };
    }
    await new Promise((resolve) => setTimeout(resolve, 2000));
  }
  throw new Error(`agent produced no pull request for ${workspace.name}`);
}

export async function recordMessages(sessionId: string, messages: string[]): Promise<void> {
  const response = await internal(`${api()}/internal/sessions/${sessionId}/events`, {
    method: "POST",
    body: JSON.stringify({ kind: "user_message", payload: { messages } }),
  });
  if (!response.ok) throw new Error(`recordMessages ${response.status}`);
}

export async function mirror(input: { sessionId: string; slackThread?: string }, prUrl: string): Promise<void> {
  const response = await internal(`${api()}/internal/sessions/${input.sessionId}/mirror`, {
    method: "POST",
    body: JSON.stringify({ prUrl, slackThread: input.slackThread ?? null }),
  });
  if (!response.ok) throw new Error(`mirror ${response.status}`);
}

export async function applyApproval(sessionId: string, payload: string): Promise<void> {
  const response = await internal(`${api()}/internal/sessions/${sessionId}/approval`, {
    method: "POST",
    body: payload || "{}",
  });
  if (!response.ok) throw new Error(`applyApproval ${response.status}`);
}

export async function changeOwner(sessionId: string, ownerId: string): Promise<void> {
  const response = await internal(`${api()}/internal/sessions/${sessionId}/owner`, {
    method: "POST",
    body: JSON.stringify({ ownerId }),
  });
  if (!response.ok) throw new Error(`changeOwner ${response.status}`);
}

export async function deleteWorkspace(workspace: WorkspaceRef): Promise<void> {
  const response = await internal(`${launcher()}/v1/sandboxes/${workspace.namespace}/${workspace.name}`, {
    method: "DELETE",
  });
  if (!response.ok && response.status !== 404) throw new Error(`deleteWorkspace ${response.status}`);
}
