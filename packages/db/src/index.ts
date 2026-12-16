import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { Pool } from "pg";
import type {
  AuditEvent,
  Principal,
  Session,
  SessionEvent,
  SessionState,
} from "@agent-platform/api-types";
import type { Integration, SessionFilter, SessionStore, StoredPullRequest, UseCaseDraft } from "@agent-platform/session";

const here = dirname(fileURLToPath(import.meta.url));

export function migrationDir(): string {
  const candidates = [
    join(here, "..", "migrations"),
    join(process.cwd(), "packages/db/migrations"),
    join(process.cwd(), "../../packages/db/migrations"),
  ];
  for (const dir of candidates) {
    if (existsSync(dir)) return dir;
  }
  return candidates[0];
}

export async function migrate(pool: Pool): Promise<void> {
  const files = readdirSync(migrationDir())
    .filter((name) => name.endsWith(".sql"))
    .sort();
  const client = await pool.connect();
  try {
    await client.query(`CREATE TABLE IF NOT EXISTS schema_migrations (
      version text PRIMARY KEY,
      applied_at timestamptz NOT NULL DEFAULT now()
    )`);
    for (const file of files) {
      const applied = await client.query("SELECT 1 FROM schema_migrations WHERE version = $1", [file]);
      if (applied.rowCount) continue;
      const sql = readFileSync(join(migrationDir(), file), "utf8");
      await client.query("BEGIN");
      try {
        await client.query(sql);
        await client.query("INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", [file]);
        await client.query("COMMIT");
      } catch (err) {
        await client.query("ROLLBACK");
        throw err;
      }
    }
  } finally {
    client.release();
  }
}

interface SessionRow {
  id: string;
  owner_id: string;
  agent_id: string;
  info_class_id: string;
  state: SessionState;
  trigger_source: Session["triggerSource"];
  repo: string;
  task: string;
  base_branch: string;
  workflow_id: string;
  slack_thread: string | null;
  pr_url: string | null;
  created_at: Date;
}

function mapSession(row: SessionRow): Session {
  return {
    id: row.id,
    ownerId: row.owner_id,
    agentId: row.agent_id,
    infoClassId: row.info_class_id,
    state: row.state,
    triggerSource: row.trigger_source,
    repo: row.repo,
    task: row.task,
    baseBranch: row.base_branch,
    workflowId: row.workflow_id,
    slackThread: row.slack_thread,
    prUrl: row.pr_url,
    createdAt: row.created_at.toISOString(),
  };
}

export class PgStore implements SessionStore {
  private readonly pool: Pool;

  constructor(pool: Pool) {
    this.pool = pool;
  }

  async insertSession(session: Session): Promise<void> {
    await this.pool.query(
      `INSERT INTO sessions (
        id, owner_id, agent_id, info_class_id, state, trigger_source, repo, task, base_branch, workflow_id, slack_thread, pr_url, created_at
      ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
      [
        session.id,
        session.ownerId,
        session.agentId,
        session.infoClassId,
        session.state,
        session.triggerSource,
        session.repo,
        session.task,
        session.baseBranch,
        session.workflowId,
        session.slackThread,
        session.prUrl,
        session.createdAt,
      ],
    );
  }

  async updateState(id: string, state: SessionState, prUrl?: string): Promise<void> {
    await this.pool.query(
      `UPDATE sessions SET state = $2, pr_url = COALESCE($3, pr_url) WHERE id = $1`,
      [id, state, prUrl ?? null],
    );
  }

  async getSession(id: string): Promise<Session | null> {
    const result = await this.pool.query<SessionRow>("SELECT * FROM sessions WHERE id = $1", [id]);
    const row = result.rows[0];
    return row ? mapSession(row) : null;
  }

  async listSessions(filter: SessionFilter): Promise<Session[]> {
    const clauses: string[] = [];
    const values: unknown[] = [];
    if (filter.state) {
      values.push(filter.state);
      clauses.push(`state = $${values.length}`);
    }
    if (filter.ownerId) {
      values.push(filter.ownerId);
      clauses.push(`owner_id = $${values.length}`);
    }
    const where = clauses.length ? `WHERE ${clauses.join(" AND ")}` : "";
    const result = await this.pool.query<SessionRow>(`SELECT * FROM sessions ${where} ORDER BY created_at DESC`, values);
    return result.rows.map(mapSession);
  }

  async appendEvent(event: Omit<SessionEvent, "id" | "seq" | "createdAt">): Promise<SessionEvent> {
    const result = await this.pool.query<{ id: string; seq: number; created_at: Date }>(
      `INSERT INTO session_events (session_id, seq, kind, payload)
       VALUES (
         $1,
         COALESCE((SELECT MAX(seq) FROM session_events WHERE session_id = $1), 0) + 1,
         $2,
         $3::jsonb
       )
       RETURNING id, seq, created_at`,
      [event.sessionId, event.kind, JSON.stringify(event.payload)],
    );
    const row = result.rows[0];
    if (!row) throw new Error("event insert failed");
    return {
      id: Number(row.id),
      sessionId: event.sessionId,
      seq: row.seq,
      kind: event.kind,
      payload: event.payload,
      createdAt: row.created_at.toISOString(),
    };
  }

  async listEvents(sessionId: string, afterSeq: number): Promise<SessionEvent[]> {
    const result = await this.pool.query<{ id: string; seq: number; kind: string; payload: Record<string, unknown>; created_at: Date }>(
      `SELECT id, seq, kind, payload, created_at FROM session_events
       WHERE session_id = $1 AND seq > $2 ORDER BY seq`,
      [sessionId, afterSeq],
    );
    return result.rows.map((row) => ({
      id: Number(row.id),
      sessionId,
      seq: row.seq,
      kind: row.kind,
      payload: row.payload,
      createdAt: row.created_at.toISOString(),
    }));
  }

  async appendAudit(event: AuditEvent): Promise<void> {
    await this.pool.query(
      `INSERT INTO audit_log (session_id, principal_id, action, decision, detail)
       VALUES ($1, $2, $3, $4, $5::jsonb)`,
      [event.sessionId ?? null, event.principalId ?? null, event.action, event.decision ?? null, JSON.stringify(event.detail)],
    );
  }

  async upsertPrincipal(input: { ssoSub?: string; slackUserId?: string; name: string }): Promise<Principal> {
    if (input.ssoSub) {
      const existing = await this.getPrincipalBySub(input.ssoSub);
      if (existing) return existing;
    }
    if (input.slackUserId) {
      const existing = await this.getPrincipalBySlack(input.slackUserId);
      if (existing) return existing;
    }
    const result = await this.pool.query<{ id: string }>(
      `INSERT INTO principals (id, kind, sso_sub, slack_user_id, name, max_class)
       VALUES (gen_random_uuid(), 'person', $1, $2, $3, 'internal') RETURNING id`,
      [input.ssoSub ?? null, input.slackUserId ?? null, input.name],
    );
    const id = result.rows[0]?.id;
    if (!id) throw new Error("principal insert failed");
    return { id, kind: "person", ssoSub: input.ssoSub ?? null, slackUserId: input.slackUserId ?? null, name: input.name, maxClass: "internal" };
  }

  async getPrincipalBySub(sub: string): Promise<Principal | null> {
    const result = await this.pool.query<{ id: string; kind: "person"; sso_sub: string | null; slack_user_id: string | null; name: string; max_class: string }>(
      "SELECT id, kind, sso_sub, slack_user_id, name, max_class FROM principals WHERE sso_sub = $1",
      [sub],
    );
    return mapPrincipal(result.rows[0]);
  }

  async getPrincipalBySlack(slackUserId: string): Promise<Principal | null> {
    const result = await this.pool.query<{ id: string; kind: "person" | "service_account"; sso_sub: string | null; slack_user_id: string | null; name: string; max_class: string }>(
      "SELECT id, kind, sso_sub, slack_user_id, name, max_class FROM principals WHERE slack_user_id = $1",
      [slackUserId],
    );
    return mapPrincipal(result.rows[0]);
  }

  async getPrincipal(id: string): Promise<Principal | null> {
    const result = await this.pool.query<{ id: string; kind: "person" | "service_account"; sso_sub: string | null; slack_user_id: string | null; name: string; max_class: string }>(
      "SELECT id, kind, sso_sub, slack_user_id, name, max_class FROM principals WHERE id = $1",
      [id],
    );
    return mapPrincipal(result.rows[0]);
  }

  async updateOwner(id: string, ownerId: string): Promise<void> {
    await this.pool.query("UPDATE sessions SET owner_id = $2 WHERE id = $1", [id, ownerId]);
  }

  async upsertServiceAccount(input: { name: string; maxClass: string }): Promise<Principal> {
    const existing = await this.pool.query<{ id: string; kind: "service_account"; sso_sub: string | null; slack_user_id: string | null; name: string; max_class: string }>(
      "SELECT id, kind, sso_sub, slack_user_id, name, max_class FROM principals WHERE kind = 'service_account' AND name = $1",
      [input.name],
    );
    const found = mapPrincipal(existing.rows[0]);
    if (found) return found;
    const result = await this.pool.query<{ id: string }>(
      `INSERT INTO principals (id, kind, name, max_class) VALUES (gen_random_uuid(), 'service_account', $1, $2) RETURNING id`,
      [input.name, input.maxClass],
    );
    const id = result.rows[0]?.id;
    if (!id) throw new Error("service account insert failed");
    return { id, kind: "service_account", ssoSub: null, slackUserId: null, name: input.name, maxClass: input.maxClass };
  }

  async raiseClass(id: string, infoClass: string): Promise<void> {
    await this.pool.query("UPDATE sessions SET info_class_id = $2, connection_generation = connection_generation + 1 WHERE id = $1", [id, infoClass]);
  }

  async saveIntegration(input: { provider: string; scope: "user" | "shared"; principalId: string; secretRef: string }): Promise<Integration> {
    const result = await this.pool.query<{ id: string }>(
      "INSERT INTO integrations (id, provider, scope, principal_id, secret_ref) VALUES (gen_random_uuid(), $1, $2, $3, $4) RETURNING id",
      [input.provider, input.scope, input.principalId, input.secretRef],
    );
    const id = result.rows[0]?.id;
    if (!id) throw new Error("integration insert failed");
    return { id, ...input };
  }

  async listIntegrations(principalId: string): Promise<Integration[]> {
    const result = await this.pool.query<{ id: string; provider: string; scope: "user" | "shared"; principal_id: string; secret_ref: string }>(
      "SELECT id, provider, scope, principal_id, secret_ref FROM integrations WHERE scope = 'shared' OR principal_id = $1 ORDER BY created_at",
      [principalId],
    );
    return result.rows.map((row) => ({
      id: row.id,
      provider: row.provider,
      scope: row.scope,
      principalId: row.principal_id,
      secretRef: row.secret_ref,
    }));
  }

  async deleteIntegration(id: string, principalId: string): Promise<void> {
    const result = await this.pool.query("DELETE FROM integrations WHERE id = $1 AND principal_id = $2", [id, principalId]);
    if (result.rowCount === 0) throw new Error("integration not found");
  }

  async upsertPullRequest(input: { repo: string; number: number; url: string; authorKind: "agent" | "human" | "bot"; merged: boolean }): Promise<StoredPullRequest> {
    const result = await this.pool.query<{ id: string; repo: string; number: number; url: string; author_kind: "agent" | "human" | "bot"; created_at: Date; merged_at: Date | null }>(
      `INSERT INTO pull_requests (id, repo, number, url, author_kind, merged_at)
       VALUES (gen_random_uuid(), $1, $2, $3, $4, CASE WHEN $5 THEN now() ELSE NULL END)
       ON CONFLICT (repo, number) DO UPDATE SET
         url = EXCLUDED.url,
         author_kind = EXCLUDED.author_kind,
         merged_at = CASE WHEN $5 THEN COALESCE(pull_requests.merged_at, now()) ELSE pull_requests.merged_at END
       RETURNING id, repo, number, url, author_kind, created_at, merged_at`,
      [input.repo, input.number, input.url, input.authorKind, input.merged],
    );
    return mapPullRequest(result.rows[0]);
  }

  async listPullRequests(): Promise<StoredPullRequest[]> {
    const result = await this.pool.query<{ id: string; repo: string; number: number; url: string; author_kind: "agent" | "human" | "bot"; created_at: Date; merged_at: Date | null }>(
      "SELECT id, repo, number, url, author_kind, created_at, merged_at FROM pull_requests ORDER BY created_at",
    );
    return result.rows.map((row) => mapPullRequest(row));
  }

  async saveUseCase(input: { ownerId: string; name: string; document: string }): Promise<UseCaseDraft> {
    const result = await this.pool.query<{ id: string }>(
      "INSERT INTO usecase_drafts (id, owner_id, name, document) VALUES (gen_random_uuid(), $1, $2, $3) RETURNING id",
      [input.ownerId, input.name, input.document],
    );
    const id = result.rows[0]?.id;
    if (!id) throw new Error("use case insert failed");
    return { id, ...input };
  }

  async listUseCases(ownerId: string): Promise<UseCaseDraft[]> {
    const result = await this.pool.query<{ id: string; owner_id: string; name: string; document: string }>(
      "SELECT id, owner_id, name, document FROM usecase_drafts WHERE owner_id = $1 ORDER BY created_at",
      [ownerId],
    );
    return result.rows.map((row) => ({ id: row.id, ownerId: row.owner_id, name: row.name, document: row.document }));
  }
}

function mapPullRequest(row: { id: string; repo: string; number: number; url: string; author_kind: "agent" | "human" | "bot"; created_at: Date; merged_at: Date | null } | undefined): StoredPullRequest {
  if (!row) throw new Error("pull request missing");
  return {
    id: row.id,
    repo: row.repo,
    number: row.number,
    url: row.url,
    authorKind: row.author_kind,
    createdAt: row.created_at.toISOString(),
    mergedAt: row.merged_at ? row.merged_at.toISOString() : null,
  };
}

function mapPrincipal(
  row: { id: string; kind: "person" | "service_account"; sso_sub: string | null; slack_user_id: string | null; name: string; max_class: string } | undefined,
): Principal | null {
  if (!row) return null;
  return { id: row.id, kind: row.kind, ssoSub: row.sso_sub, slackUserId: row.slack_user_id, name: row.name, maxClass: row.max_class };
}
