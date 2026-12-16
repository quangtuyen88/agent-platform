# Feature map

Each row is one feature from the platform spec (`uploads/haro-platform-page.canvas.tsx` in the design handoff). Status is `done` when the behavior is implemented and covered by a test, `stubbed` when an interface or template is tested but a required step does not run, and `not done` when the behavior is absent.

Counts: **33 done**, **19 stubbed**, **0 not done**. 52 features.

| ID | Feature | Status | Code | Test |
| --- | --- | --- | --- | --- |
| T1 | Slack mention or DM opens a session | done | `apps/slack-gateway/src/index.ts` | `apps/slack-gateway/src/slack.test.ts` |
| T2 | Web chat opens a session | done | `apps/web/app/api/sessions/route.ts` | `packages/session/src/session.test.ts` |
| T3 | Schedule trigger | stubbed | `internal/trigger/cron.go`, `services/trigger-engine/main.go` | `internal/trigger/trigger_test.go`. Cron match is tested. Nothing calls the session API when a schedule is due. |
| T4 | GitHub, Slack, GitLab, and Alertmanager events | stubbed | `internal/webhooks/webhooks.go`, `apps/webhook-gateway/src/verify.ts`, `services/trigger-engine/main.go` | `internal/webhooks/webhooks_test.go`, `apps/webhook-gateway/src/verify.test.ts`. A verified event is evaluated. A match does not open a session. |
| T5 | CEL filter, sample test, invalid filter cannot be saved | done | `internal/trigger/trigger.go` `Validate` and `Test` | `internal/trigger/trigger_test.go`, `tests/e2e/kind.sh` |
| T6 | Trigger is event, filter, and action | done | `internal/trigger/trigger.go` `Trigger` | `internal/trigger/trigger_test.go` `Save` |
| T7 | Loop guard and launch limit | done | `internal/trigger/trigger.go` `Handle` | `internal/trigger/trigger_test.go` |
| I1 | Run as the requester | done | `internal/credentials/credentials.go`, `apps/web/lib/platform.ts` | `internal/credentials/credentials_test.go` |
| I2 | Service account principal | done | `internal/credentials/credentials.go` `github-installation-token`, `packages/db/migrations/002_phase234.sql` | `internal/credentials/installation_test.go` |
| I3 | Principal is separate from the agent | done | `packages/session/src/index.ts` `createSession` | `packages/session/src/session.test.ts` |
| I4 | Personal and shared integrations | stubbed | `packages/db/migrations/001_init.sql` `integrations`, `packages/policy/src/index.ts` `assertSecretRef` | `packages/policy/src/policy.test.ts`. The table and the secret_ref check exist. No API reads or writes a row. |
| I5 | Takeover changes the owner for later turns | done | `packages/session/src/index.ts` `takeoverSession`, `apps/web/app/api/sessions/[id]/takeover/route.ts`, `services/worker/src/workflows.ts` | `packages/session/src/session.test.ts`, `services/worker/src/workflow.test.ts`, `tests/e2e/kind.sh` |
| W1 | One workspace pod per session | done | `internal/sandbox/build.go` | `internal/sandbox/build_test.go`, `tests/e2e/kind.sh` |
| W2 | agent-sandbox Sandbox | done | `internal/sandbox/apply.go`, `deploy/helm/agent-platform` | `internal/launcher/server_test.go` |
| W3 | TTL is ours, not a 24 hour product cap | done | `deploy/helm/agent-platform/values.yaml` `sandbox.ttlSeconds` | Helm render in `make helm-lint` |
| W4 | Private VPC, no public node egress | done | `deploy/terraform/vpc.tf`, `deploy/helm/agent-platform/templates` NetworkPolicy | `make tf-validate`, kubeconform. Not applied. |
| W5 | Dev environment with Docker | stubbed | `images/workspace-dev/Dockerfile` | The image has tini and no dockerd. gVisor cannot host a Docker daemon. Kata stays off. See `docs/spikes.md`. |
| W6 | devcontainer.json | done | `internal/devcontainer/parse.go` | `internal/devcontainer/parse_test.go` |
| W7 | Environment profiles | stubbed | `packages/db/migrations/002_phase234.sql` `env_profiles`, `usecases/*.yaml` | `internal/usecase/load_test.go`. The launcher does not select the image from the profile. |
| A1 | Claude Code headless adapter | done | `packages/agent-runtime/src/index.ts` | `packages/agent-runtime/src/runtime.test.ts` |
| A2 | Codex CLI and OpenHands adapters | done | `packages/agent-runtime/src/index.ts`, `internal/sandbox/build.go` | `packages/agent-runtime/src/runtime.test.ts`, `internal/sandbox/build_test.go`. The workspace image does not vendor those CLIs. |
| A3 | Agent is prompt, environment, tools, and skills | done | `internal/sandbox/build.go` `SKILLS`, `packages/db/migrations/002_phase234.sql` | `internal/sandbox/build_test.go` |
| A4 | Remote MCP server gated by class | stubbed | `services/mcp-server/src/index.ts`, `deploy/helm/agent-platform/templates/phase234.yaml` | `services/mcp-server/src/mcp.test.ts`. This is a class-aware HTTP tool gate, not MCP JSON-RPC, and the egress proxy does not front it. |
| A5 | AI workflow of agent steps and code steps | done | `services/worker/src/ai-workflow.ts` | `services/worker/src/ai-workflow.test.ts` |
| A6 | Durable Temporal session workflow | done | `services/worker/src/workflows.ts` | `services/worker/src/workflow.test.ts` |
| S1 | Envoy sidecar relays egress | done | `deploy/helm/agent-platform/templates` sidecar | `tests/e2e/kind.sh` |
| S2 | Allowlist on the egress proxy | done | `internal/egress/proxy.go`, `deploy/egress/allowlist.yaml` | `internal/egress/proxy_test.go` |
| S3 | Credential swap, placeholder in the pod | done | `internal/credentials/credentials.go` | `internal/credentials/credentials_test.go`, `tests/e2e/kind.sh` |
| S4 | Denial tells the agent how to ask | done | `internal/policy/policy.go` | `internal/policy/policy_test.go`, `internal/egress/proxy_test.go` |
| S5 | Pending egress request, Slack or web decision, allowlist update, Temporal signal | done | `internal/approval/approval.go`, `internal/egress/proxy.go`, `apps/web/app/api/approvals/route.ts`, `apps/web/app/api/approvals/decision/route.ts`, `apps/slack-gateway/src/deliver.ts`, `services/worker/src/workflows.ts` | `internal/egress/approval_test.go`, `apps/web/lib/proxy-grant.test.ts`, `apps/slack-gateway/src/deliver.test.ts`, `services/worker/src/workflow.test.ts`, `tests/e2e/kind.sh`. The web decision forwards to the proxy when `EGRESS_PROXY_URL` is set. |
| S6 | Agent-written reason is displayed and not scored | done | `packages/policy/src/index.ts` `riskStatus`, `internal/approval/approval.go` | `packages/policy/src/policy.test.ts`, `internal/approval/approval_test.go` |
| S7 | One information class on the session | done | `packages/db/migrations/001_init.sql`, `packages/session/src/index.ts` | `packages/session/src/session.test.ts` |
| S8 | Class chooses tools, viewers, and destinations | done | `usecases/_policy/info-classes.yaml`, `packages/policy/src/index.ts`, `services/mcp-server/src/index.ts` | `packages/policy/src/policy.test.ts`, `services/mcp-server/src/mcp.test.ts` |
| S9 | Owner-approved class raise, no downgrade, reset open connections | stubbed | `packages/policy/src/index.ts` `canRaise`, `packages/session/src/index.ts` `raiseSessionClass`, `packages/db/migrations/002_phase234.sql` | `packages/policy/src/policy.test.ts`, `packages/session/src/session.test.ts`. The proxy returns `X-Connection-Generation`. It does not close live TCP connections. |
| S10 | Confidential traffic stays on in-VPC vLLM or SGLang | done | `internal/llmgateway/server.go`, `deploy/helm/vllm`, `deploy/terraform/nodes.tf` GPU node group | `internal/llmgateway/server_test.go`, `make helm-lint`, `make tf-validate`, `tests/e2e/kind.sh` mock local model. The chart and Terraform are not applied. |
| S11 | Append-only audit | done | `internal/audit/audit.go`, `packages/db` | `internal/audit` tests, `packages/terminal/src/terminal.test.ts` |
| U1 | Session list, chat, and event stream | done | `apps/web/app/sessions/page.tsx`, `apps/web/app/sessions/[id]/page.tsx` | `npm run build -w @agent-platform/web` |
| U2 | PR, CI, and diff tab | stubbed | `apps/web/app/sessions/[id]/page.tsx` changes tab | The tab shows the stored pull-request URL. It does not load CI or a diff. |
| U3 | Preview tab and web terminal | stubbed | `packages/preview/src/index.ts`, `packages/terminal/src/index.ts`, `apps/web/app/api/sessions/[id]/preview/route.ts`, `apps/web/app/api/sessions/[id]/terminal/route.ts` | `packages/preview/src/preview.test.ts`, `packages/terminal/src/terminal.test.ts`. Preview needs `PREVIEW_UPSTREAM`. The terminal audits the command and does not exec into the pod. |
| U4 | Slack thread reply | done | `apps/slack-gateway/src/deliver.ts`, `apps/web/app/api/internal/[...path]/route.ts` | `apps/slack-gateway/src/deliver.test.ts` |
| K1 | Sessions and people over 30 days | done | `packages/kpi/src/index.ts` `sessionKpi`, `apps/web/app/kpi/page.tsx` | `packages/kpi/src/kpi.test.ts` |
| K2 | Pull-request week-over-week | stubbed | `packages/kpi/src/index.ts` `prKpi`, `apps/web/app/api/kpi/route.ts` | `packages/kpi/src/kpi.test.ts`. The page treats every session pull request as an unmerged agent pull request. There is no webhook-synced `pull_requests` table in the query. |
| K3 | Daily pull requests by agent, human, and bot | stubbed | `packages/kpi/src/index.ts` `prsByDay`, `apps/web/app/kpi/page.tsx` | `packages/kpi/src/kpi.test.ts`. Same source limitation as K2. |
| K4 | Cost and usage | stubbed | `packages/kpi/src/index.ts` `costPerMergedPr`, `internal/llmgateway/server.go` usage counter | `packages/kpi/src/kpi.test.ts`, `internal/llmgateway/server_test.go`. The page does not show cost. There is no Prometheus or OpenTelemetry export. |
| C1 | Pull request from a request | done | `usecases/pr-from-request.yaml`, `services/worker/src/workflows.ts` | `internal/usecase/load_test.go`, `tests/e2e/kind.sh` |
| C2 | Flaky-test fix | stubbed | `usecases/flaky-test-fix.yaml` | `internal/usecase/load_test.go`, CEL case in `internal/trigger/trigger_test.go`. A match does not open a session. |
| C3 | Alert patrol | stubbed | `usecases/alert-patrol.yaml` | `internal/usecase/load_test.go`. Confidential class and the OpenHands runtime are selected in YAML. A match does not open a session. |
| C4 | Penetration-test review | stubbed | `usecases/pentest.yaml`, `images/workspace-dev/Dockerfile` | `internal/usecase/load_test.go`. The template is a code review on a dev-only profile. It does not run attacks. |
| C5 | Exploratory testing | stubbed | `usecases/exploratory-testing.yaml` | `internal/usecase/load_test.go`. The profile names a preview environment. The image does not include Playwright. |
| C6 | Meeting minutes | stubbed | `usecases/meeting-minutes.yaml` | `internal/usecase/load_test.go`, cron case in `internal/trigger/trigger_test.go`. The Monday schedule is not launched. |
| P1 | Teams compose a use case from blocks | stubbed | `usecases/`, `internal/usecase` | `internal/usecase/load_test.go`. YAML loads. There is no builder form. |
| P2 | Learn from measured usage | stubbed | `apps/web/app/kpi/page.tsx` | `packages/kpi/src/kpi.test.ts`. There is no weekly report job. |
