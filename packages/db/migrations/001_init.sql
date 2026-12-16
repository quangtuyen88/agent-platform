-- Phase 1 schema. Later phases add rows and behavior; the tables they need
-- already exist so those services can land without a redesign.
-- schema_migrations is created by the migrator before this file runs.

CREATE TABLE info_classes (
  id text PRIMARY KEY,
  rank int NOT NULL UNIQUE,
  description text NOT NULL,
  enabled boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE class_policies (
  info_class_id text PRIMARY KEY REFERENCES info_classes(id),
  allowed_tools text[] NOT NULL,
  viewer_group text NOT NULL,
  egress_policy_id text NOT NULL,
  model_route text NOT NULL,
  allowed_models text[] NOT NULL
);

CREATE TABLE principals (
  id uuid PRIMARY KEY,
  kind text NOT NULL CHECK (kind IN ('person', 'service_account')),
  sso_sub text UNIQUE,
  slack_user_id text UNIQUE,
  name text NOT NULL,
  max_class text NOT NULL REFERENCES info_classes(id),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agent_definitions (
  id uuid PRIMARY KEY,
  name text NOT NULL UNIQUE,
  runtime text NOT NULL CHECK (runtime IN ('claude-code', 'codex', 'openhands')),
  prompt text NOT NULL DEFAULT '',
  env_profile_id uuid,
  tools text[] NOT NULL DEFAULT '{}',
  skills text[] NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE env_profiles (
  id uuid PRIMARY KEY,
  name text NOT NULL UNIQUE,
  image text NOT NULL,
  cpu text NOT NULL,
  memory text NOT NULL,
  ephemeral_storage text NOT NULL,
  ttl_seconds int NOT NULL,
  sandbox_runtime text NOT NULL CHECK (sandbox_runtime IN ('gvisor', 'kata', 'runc')),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  id uuid PRIMARY KEY,
  owner_id uuid NOT NULL REFERENCES principals(id),
  agent_id uuid NOT NULL REFERENCES agent_definitions(id),
  info_class_id text NOT NULL REFERENCES info_classes(id),
  state text NOT NULL CHECK (state IN (
    'queued', 'provisioning', 'running', 'waiting_approval',
    'completed', 'failed', 'cancelled', 'expired'
  )),
  trigger_source text NOT NULL CHECK (trigger_source IN ('slack', 'web', 'schedule', 'event')),
  trigger_id uuid,
  repo text NOT NULL,
  task text NOT NULL,
  base_branch text NOT NULL DEFAULT 'main',
  workflow_id text NOT NULL,
  slack_thread text,
  pr_url text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE session_events (
  id bigserial PRIMARY KEY,
  session_id uuid NOT NULL REFERENCES sessions(id),
  seq int NOT NULL,
  kind text NOT NULL,
  payload jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id, seq)
);

CREATE TABLE workspaces (
  id uuid PRIMARY KEY,
  session_id uuid NOT NULL REFERENCES sessions(id),
  k8s_namespace text NOT NULL,
  k8s_name text NOT NULL,
  phase text NOT NULL,
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE triggers (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('schedule', 'event')),
  source text,
  event_type text,
  cel_filter text,
  cron text,
  agent_id uuid REFERENCES agent_definitions(id),
  principal_id uuid REFERENCES principals(id),
  launch_limit int,
  launch_window_seconds int,
  enabled boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE trigger_runs (
  id uuid PRIMARY KEY,
  trigger_id uuid NOT NULL REFERENCES triggers(id),
  event_ref text,
  matched boolean NOT NULL,
  session_id uuid REFERENCES sessions(id),
  skipped_reason text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE egress_policies (
  id text PRIMARY KEY,
  name text NOT NULL UNIQUE
);

CREATE TABLE egress_rules (
  id uuid PRIMARY KEY,
  policy_id text NOT NULL REFERENCES egress_policies(id),
  host text NOT NULL,
  port int NOT NULL,
  methods text[] NOT NULL,
  path_prefix text NOT NULL,
  info_class_id text REFERENCES info_classes(id),
  created_by_approval uuid
);

CREATE TABLE approvals (
  id uuid PRIMARY KEY,
  kind text NOT NULL CHECK (kind IN ('egress', 'class_raise')),
  session_id uuid NOT NULL REFERENCES sessions(id),
  request jsonb NOT NULL,
  agent_reason text,
  status text NOT NULL CHECK (status IN ('pending', 'approved', 'denied', 'expired')),
  decided_by uuid REFERENCES principals(id),
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE integrations (
  id uuid PRIMARY KEY,
  provider text NOT NULL,
  scope text NOT NULL CHECK (scope IN ('user', 'shared')),
  principal_id uuid REFERENCES principals(id),
  secret_ref text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE pull_requests (
  id uuid PRIMARY KEY,
  repo text NOT NULL,
  number int,
  url text,
  session_id uuid REFERENCES sessions(id),
  author_kind text NOT NULL CHECK (author_kind IN ('agent', 'human', 'bot')),
  created_at timestamptz NOT NULL DEFAULT now(),
  merged_at timestamptz
);

CREATE TABLE usage_records (
  id bigserial PRIMARY KEY,
  session_id uuid REFERENCES sessions(id),
  model text NOT NULL,
  route text NOT NULL,
  input_tokens bigint NOT NULL DEFAULT 0,
  output_tokens bigint NOT NULL DEFAULT 0,
  at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_log (
  id bigserial PRIMARY KEY,
  at timestamptz NOT NULL DEFAULT now(),
  session_id uuid,
  principal_id uuid,
  action text NOT NULL,
  decision text,
  detail jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX sessions_owner_idx ON sessions (owner_id);
CREATE INDEX sessions_state_idx ON sessions (state);
CREATE INDEX session_events_session_idx ON session_events (session_id, seq);
CREATE INDEX audit_log_session_idx ON audit_log (session_id, id);
CREATE INDEX audit_log_at_idx ON audit_log (at);

CREATE OR REPLACE FUNCTION reject_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END;
$$;

CREATE TRIGGER session_events_append_only
  BEFORE UPDATE OR DELETE ON session_events
  FOR EACH ROW EXECUTE FUNCTION reject_mutation();

CREATE TRIGGER audit_log_append_only
  BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION reject_mutation();

CREATE OR REPLACE FUNCTION sessions_require_enabled_class() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM info_classes WHERE id = NEW.info_class_id AND enabled
  ) THEN
    RAISE EXCEPTION 'info class % is not enabled', NEW.info_class_id;
  END IF;
  NEW.updated_at = now();
  RETURN NEW;
END;
$$;

CREATE TRIGGER sessions_class_enabled
  BEFORE INSERT OR UPDATE ON sessions
  FOR EACH ROW EXECUTE FUNCTION sessions_require_enabled_class();

INSERT INTO info_classes (id, rank, description, enabled) VALUES
  ('internal', 10, 'Company-internal data. Approved external model APIs through the egress proxy.', true),
  ('confidential', 20, 'Sensitive data. Disabled until a local model route exists.', false);

INSERT INTO class_policies (info_class_id, allowed_tools, viewer_group, egress_policy_id, model_route, allowed_models) VALUES
  ('internal', ARRAY['github','ci-readonly','docs-mcp'], 'group:all-employees', 'internal-default', 'external-approved', ARRAY['claude-sonnet','claude-haiku']),
  ('confidential', ARRAY['github','ci-readonly','docs-mcp','prod-logs-mcp','data-platform-mcp'], 'group:confidential-cleared', 'confidential-minimal', 'local', ARRAY[]::text[]);

INSERT INTO egress_policies (id, name) VALUES
  ('internal-default', 'internal-default'),
  ('confidential-minimal', 'confidential-minimal');

INSERT INTO egress_rules (id, policy_id, host, port, methods, path_prefix, info_class_id) VALUES
  ('11111111-1111-4111-8111-111111111111', 'internal-default', 'api.github.com', 443, ARRAY['GET','POST','PATCH','PUT'], '/repos/', 'internal'),
  ('22222222-2222-4222-8222-222222222222', 'internal-default', 'api.anthropic.com', 443, ARRAY['POST'], '/v1/', 'internal');

INSERT INTO env_profiles (id, name, image, cpu, memory, ephemeral_storage, ttl_seconds, sandbox_runtime) VALUES
  ('33333333-3333-4333-8333-333333333333', 'dev-default', 'agent-platform/workspace-base:dev', '2', '8Gi', '20Gi', 14400, 'gvisor');

INSERT INTO agent_definitions (id, name, runtime, prompt, env_profile_id, tools, skills) VALUES
  ('44444444-4444-4444-8444-444444444444', 'claude-code', 'claude-code', '', '33333333-3333-4333-8333-333333333333', ARRAY['github'], ARRAY[]::text[]);
