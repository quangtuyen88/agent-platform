# Agent Platform

Internal coding-agent platform. A person starts a session from Slack or the web UI with a task, a GitHub repo, and an information class (`internal` or `confidential`). The platform creates an [agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox) `Sandbox`, runs the selected runtime (Claude Code, Codex CLI, or OpenHands) inside it, and the agent opens a pull request. Status and the pull-request link come back to Slack and the web UI.

The agent runs with the requester's GitHub permissions, or with a service-account installation token when the principal is a service account. The sandbox never receives a GitHub token or a model key. An Envoy sidecar sends HTTP to an egress proxy, and only that proxy reads AWS Secrets Manager. Egress is deny-by-default. A denied destination returns `request_egress` guidance. A person approves or denies that request from the web UI or Slack, the proxy updates the session allowlist, and Temporal receives `approval_decided`. The text the agent writes is shown to the reviewer and is not scored.

`confidential` is routed only to in-VPC vLLM or SGLang. `internal` may use an approved external model. Optional PII masking tokenizes the external prompt and restores the response. Unknown classes fail closed. A class can be raised with an owner approval and cannot be lowered.

[FEATURES.md](FEATURES.md) maps all 52 spec features to a code path, a test, and an honest status.

Production is Amazon EKS. Local development is kind (runc) plus docker-compose for Postgres, Temporal, and the control plane. Nothing in this repo applies Terraform to a live account.

## Architecture

```mermaid
flowchart TB
  subgraph clients
    Slack[Slack]
    Browser[Web UI]
  end
  subgraph eks [EKS]
    ALB[internal ALB]
    Web[web API]
    Worker[Temporal worker]
    Launcher[sandbox-launcher]
    Proxy[egress proxy]
    Sandbox[Sandbox pod + Envoy sidecar]
    ALB --> Web
    Worker --> Launcher
    Launcher --> Sandbox
    Sandbox --> Proxy
  end
  Slack --> ALB
  Browser --> ALB
  Web --> Temporal
  Web --> RDS[(RDS PostgreSQL)]
  Worker --> Temporal
  Proxy --> SM[Secrets Manager via IRSA]
  Proxy --> GH[api.github.com]
  Proxy --> Anth[api.anthropic.com]
```

On kind, the ALB, RDS, and Secrets Manager are replaced by port-forwards, Postgres in compose, and a fixture token that exists only on the proxy.

## Repository

| Path | What it is |
| --- | --- |
| `apps/web` | Next.js sessions, approvals, KPI, preview, and terminal |
| `apps/slack-gateway` | Slack Bolt. Real `chat.postMessage` when a bot token is set; dev mode logs |
| `apps/oidc-stub` | Local OIDC issuer with PKCE. Not a production IdP |
| `apps/webhook-gateway` | GitHub, Slack, GitLab, and Alertmanager signature checks |
| `services/worker` | Temporal `SessionWorkflow`, approval and takeover signals, AI workflow steps |
| `services/sandbox-launcher` | Creates and deletes `Sandbox` objects |
| `services/egress-proxy` | Allowlist, credential injection, and approval grants |
| `services/llm-gateway` | Class routing, optional PII mask, mock local model |
| `services/trigger-engine` | CEL filters, cron schedules, launch limits |
| `services/mcp-server` | Class-gated tool HTTP API |
| `packages/db` | Postgres migrations and store |
| `packages/kpi`, `packages/oidc`, `packages/preview`, `packages/terminal` | Dashboard math, PKCE, preview proxy, audited terminal |
| `images/workspace-base` | Fake `claude` that commits and opens a pull request |
| `images/workspace-dev`, `images/workspace-light` | Heavier and lighter session images. No dockerd |
| `deploy/helm/agent-platform` | Chart. `values-kind.yaml` and `values-eks.yaml` |
| `deploy/helm/vllm`, `deploy/helm/presidio` | In-VPC model and the Presidio analyzer |
| `deploy/terraform` | EKS, gVisor and GPU node groups, IRSA, RDS, ECR, ALB controller |
| `docs/adr` | Decisions |
| `docs/spikes.md` | Open spikes |
| `usecases/` | Use-case templates |
| `FEATURES.md` | Spec feature to code, test, and status |

## Run locally

Prerequisites: Node 22, Go 1.22, Docker, kind, kubectl, Helm.

```bash
npm ci
cp .env.example .env
docker compose up -d postgres temporal mock-github egress-proxy oidc-stub
# in separate shells, from the repo root:
npm run dev -w @agent-platform/web
npm run start -w @agent-platform/worker
npm run start -w @agent-platform/slack-gateway
```

Open `http://127.0.0.1:3000/login`. Continue runs the OIDC authorization-code flow with PKCE against the local issuer and signs you in as `ada`. `DEV_AUTH=1` also accepts `X-Dev-User` on the API. Slack dev mode does not need a Slack app. Set `SLACK_BOT_TOKEN` to deliver with `chat.postMessage`. Set `EGRESS_PROXY_URL` (for example `http://127.0.0.1:8080`) so an approval decision updates the proxy allowlist.

The compose file does not start a Kubernetes cluster. Sandboxes need kind:

```bash
bash tests/e2e/kind.sh
```

That builds the proxy, llm-gateway, trigger-engine, mock GitHub, and workspace images, installs agent-sandbox v1.0.14, applies the kind Helm values with the mock local model and the trigger engine, and runs one fake agent. The script checks the pull request, the absence of `kind-fixture-token` on the sandbox pod, an egress approval grant, a confidential completion against the mock local model, a CEL match and a rejected CEL expression, and the session takeover unit test.

Kind nodes do not run gVisor. `runtimeClassName` is empty there, so the pod uses runc. Kind's default CNI does not enforce `NetworkPolicy`; the policy is still applied, and EKS enforces it with the VPC CNI plus security groups for pods. Kind publishes the proxy as a headless service. The end-to-end script also scales CoreDNS to one replica, because a kernel without the `xt_statistic` module cannot program kube-proxy rules for a multi-endpoint service, and that failure blocks DNS. EKS is unaffected. See [docs/adr/0005-network-policy.md](docs/adr/0005-network-policy.md).

## Tests

```bash
make test          # go test and npm test
make helm-lint     # helm lint, kubeconform for kind and EKS values
make tf-validate   # terraform init -backend=false && terraform validate
make e2e           # kind
```

`terraform validate` does not call AWS. Do not run `terraform apply` or `terraform plan` against a real account from this tree.

## EKS

[docs/adr/0003-eks-gvisor.md](docs/adr/0003-eks-gvisor.md) is the node decision. Short version: Terraform, not eksctl. The gVisor node group is Amazon Linux 2023 with `runsc` installed from the launch template, because Bottlerocket's read-only root cannot install `runsc` from user data. A Kata bare-metal node group exists and is off (`enable_kata_bare_metal` defaults to false). A GPU node group uses the EKS NVIDIA AMI and is defined for vLLM. The AWS Load Balancer Controller is a `helm_release` on the existing IRSA role. `make tf-validate` does not apply any of this.

Helm production values are `deploy/helm/agent-platform/values-eks.yaml`. Account ids, role ARNs, and the security group id in that file are placeholders (`000000000000`). Secret values are not in the chart. The proxy receives Secrets Manager ids and reads them with IRSA. `agent-platform-internal` and `agent-platform-db` are Kubernetes secrets created out of band.

```bash
helm template agent-platform deploy/helm/agent-platform \
  -f deploy/helm/agent-platform/values-eks.yaml
```

## What is stubbed

The full list, with the reason for each row, is [FEATURES.md](FEATURES.md). The ones that are easy to misread:

- The workspace `claude` binary is a fake agent unless you copy a real CLI to `/usr/local/bin/claude-code` and set `AGENT_RUNTIME=claude`. Codex and OpenHands are selected by command line. Their binaries are not in the image. The real CLI is still given `ANTHROPIC_API_KEY=placeholder`.
- GitHub App user-to-server and installation-token refresh are implemented and tested against an HTTP fake. No PEM is committed. On EKS the proxy loads the PEM and the OAuth client secret from Secrets Manager. Kind uses the mock scheme.
- Slack delivery is a log line when `SLACK_DEV_MODE=1` or no bot token is set. With a real token it calls `chat.postMessage`.
- OIDC is the authorization-code flow with PKCE. The local issuer is `apps/oidc-stub`. Point `OIDC_ISSUER` at the company IdP before production.
- A schedule or webhook match opens a session through `POST /api/internal/sessions/open` when `CONTROL_PLANE_URL` is set.
- The warm-pool claim builder sets per-session env and rejects secrets. The launcher still creates a cold `Sandbox`. See [docs/adr/0006-warm-pool.md](docs/adr/0006-warm-pool.md).
- vLLM, Presidio, the GPU node group, and the load balancer controller validate. They are not applied.
- Docker-in-sandbox installs rootless dockerd in `images/workspace-dev` and selects the Kata runtime class from the pentest profile. gVisor cannot run dockerd. `enable_kata_bare_metal` stays false. See [docs/adr/0011-rootless-dockerd.md](docs/adr/0011-rootless-dockerd.md).

## Open spikes

See [docs/spikes.md](docs/spikes.md).

1. Claude Code or Codex against the LLM gateway and a local vLLM or SGLang endpoint.
2. gVisor versus Kata for Docker-in-sandbox. Phase 1 does not grant `SYS_ADMIN`, `NET_ADMIN`, or `NET_RAW`.
3. TLS interception at the egress proxy so a CLI that dials `https://api.github.com` still gets a swapped credential.
