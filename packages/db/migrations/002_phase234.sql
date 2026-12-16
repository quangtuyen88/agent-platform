-- Phase 2-4: confidential route, approvals already exist, class raise cannot move down.

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS connection_generation int NOT NULL DEFAULT 0;
ALTER TABLE triggers ADD COLUMN IF NOT EXISTS sample_event jsonb NOT NULL DEFAULT '{}'::jsonb;

UPDATE info_classes
SET enabled = true,
    description = 'Sensitive data. In-VPC vLLM or SGLang only.'
WHERE id = 'confidential';

UPDATE class_policies
SET allowed_models = ARRAY['vllm','sglang']
WHERE info_class_id = 'confidential';

INSERT INTO egress_rules (id, policy_id, host, port, methods, path_prefix, info_class_id) VALUES
  ('55555555-5555-4555-8555-555555555555', 'confidential-minimal', 'api.github.com', 443, ARRAY['GET','POST','PATCH','PUT'], '/repos/', 'confidential'),
  ('66666666-6666-4666-8666-666666666666', 'confidential-minimal', 'vllm.agent-platform.svc.cluster.local', 8000, ARRAY['POST'], '/v1/', 'confidential')
ON CONFLICT (id) DO NOTHING;

CREATE OR REPLACE FUNCTION sessions_no_downgrade() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  old_rank int;
  new_rank int;
BEGIN
  IF TG_OP = 'UPDATE' AND NEW.info_class_id IS DISTINCT FROM OLD.info_class_id THEN
    SELECT rank INTO old_rank FROM info_classes WHERE id = OLD.info_class_id;
    SELECT rank INTO new_rank FROM info_classes WHERE id = NEW.info_class_id;
    IF new_rank <= old_rank THEN
      RAISE EXCEPTION 'info class cannot be downgraded from % to %', OLD.info_class_id, NEW.info_class_id;
    END IF;
    NEW.connection_generation = OLD.connection_generation + 1;
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS sessions_no_downgrade ON sessions;
CREATE TRIGGER sessions_no_downgrade
  BEFORE UPDATE ON sessions
  FOR EACH ROW EXECUTE FUNCTION sessions_no_downgrade();

INSERT INTO env_profiles (id, name, image, cpu, memory, ephemeral_storage, ttl_seconds, sandbox_runtime) VALUES
  ('77777777-7777-4777-8777-777777777777', 'light', 'agent-platform/workspace-light:dev', '500m', '1Gi', '2Gi', 3600, 'gvisor'),
  ('88888888-8888-4888-8888-888888888888', 'pentest', 'agent-platform/workspace-dev:dev', '2', '8Gi', '20Gi', 7200, 'gvisor'),
  ('99999999-9999-4999-8999-999999999999', 'exploratory', 'agent-platform/workspace-dev:dev', '2', '8Gi', '20Gi', 7200, 'gvisor')
ON CONFLICT (id) DO NOTHING;

INSERT INTO agent_definitions (id, name, runtime, prompt, env_profile_id, tools, skills) VALUES
  ('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'codex', 'codex', '', '33333333-3333-4333-8333-333333333333', ARRAY['github'], ARRAY[]::text[]),
  ('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', 'openhands', 'openhands', '', '33333333-3333-4333-8333-333333333333', ARRAY['github'], ARRAY['review']),
  ('cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'meeting-minutes', 'claude-code', 'Write meeting minutes as a documentation pull request.', '77777777-7777-4777-8777-777777777777', ARRAY['github','docs-mcp'], ARRAY['meeting-notes'])
ON CONFLICT (id) DO NOTHING;

INSERT INTO principals (id, kind, name, max_class) VALUES
  ('dddddddd-dddd-4ddd-8ddd-dddddddddddd', 'service_account', 'sa:flaky-fixer', 'internal'),
  ('eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee', 'service_account', 'sa:alert-patrol', 'confidential'),
  ('ffffffff-ffff-4fff-8fff-ffffffffffff', 'service_account', 'sa:notes', 'internal')
ON CONFLICT (id) DO NOTHING;
