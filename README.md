# Agent Platform

Phase 1 of an internal coding-agent platform. A person starts a session from Slack or the web UI with a task and a GitHub repo. The platform creates an [agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox) `Sandbox`, runs Claude Code headless (`claude -p`) inside it, and the agent opens a pull request. Status and the pull-request link come back to Slack and the web UI.

The agent runs with the requester's GitHub permissions. The sandbox never receives a GitHub token or an Anthropic key. An Envoy sidecar sends HTTP to an egress proxy, and only that proxy reads AWS Secrets Manager. Egress is deny-by-default. Only the `internal` information class can start a session.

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
| `apps/web` | Next.js session list, detail, and the internal API |
| `apps/slack-gateway` | Slack Bolt. Dev mode logs notifications instead of calling Slack |
| `apps/oidc-stub` | Local OIDC issuer. Not a production IdP |
| `apps/webhook-gateway` | Phase 3 stub |
| `services/worker` | Temporal `SessionWorkflow` |
| `services/sandbox-launcher` | Creates and deletes `Sandbox` objects |
| `services/egress-proxy` | Allowlist and credential injection |
| `services/llm-gateway` | Model-route allow or deny. Holds no API keys |
| `services/trigger-engine`, `services/mcp-server` | Later-phase stubs |
| `packages/db` | Postgres migrations and store |
| `images/workspace-base` | Fake `claude` that commits and opens a pull request |
| `deploy/helm/agent-platform` | Chart. `values-kind.yaml` and `values-eks.yaml` |
| `deploy/terraform` | EKS, gVisor node group, IRSA, RDS, ECR, Secrets Manager |
| `docs/adr` | Decisions, including language, agent-sandbox, and EKS |
| `docs/spikes.md` | Open spikes |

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

Open `http://127.0.0.1:3000/login`. The login page sends you through the OIDC stub as `ada`. `DEV_AUTH=1` also accepts `X-Dev-User` on the API. Slack dev mode does not need a Slack app.

The compose file does not start a Kubernetes cluster. Sandboxes need kind:

```bash
bash tests/e2e/kind.sh
```

That builds the proxy, mock GitHub, and workspace images, installs agent-sandbox v1.0.14, applies the kind Helm values, and runs one fake agent. The script checks that mock GitHub recorded a pull request and that the sandbox pod spec does not contain `kind-fixture-token`.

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

[docs/adr/0003-eks-gvisor.md](docs/adr/0003-eks-gvisor.md) is the decision. Short version: Terraform, not eksctl. The gVisor node group is Amazon Linux 2023 with `runsc` installed from the launch template, because Bottlerocket's read-only root cannot install `runsc` from user data. A Kata bare-metal node group exists and is off (`enable_kata_bare_metal` defaults to false).

Helm production values are `deploy/helm/agent-platform/values-eks.yaml`. Account ids, role ARNs, and the security group id in that file are placeholders (`000000000000`). Secret values are not in the chart. The proxy receives Secrets Manager ids and reads them with IRSA. `agent-platform-internal` and `agent-platform-db` are Kubernetes secrets created out of band.

```bash
helm template agent-platform deploy/helm/agent-platform \
  -f deploy/helm/agent-platform/values-eks.yaml
```

## What is stubbed

- The workspace `claude` binary is a fake agent unless you copy a real CLI to `/usr/local/bin/claude-code` and set `AGENT_RUNTIME=claude`. The real CLI is still given `ANTHROPIC_API_KEY=placeholder`.
- GitHub App user-to-server refresh is implemented and tested against an HTTP fake. No PEM is committed. On EKS the proxy loads the PEM and the OAuth client secret from Secrets Manager. Kind uses the mock scheme.
- Slack delivery is a log line when `SLACK_DEV_MODE=1` or no bot token is set.
- OIDC is a local issuer. Point `OIDC_ISSUER` at the real IdP before production.
- `confidential` is in the catalog and disabled. The Phase 1 code lock rejects it even if the YAML flag is flipped. Takeover returns 501. Approval and trigger signals are recorded and ignored.
- The warm pool is rendered on EKS so the image can be pre-pulled. Per-session env forces a cold `Sandbox`. See [docs/adr/0006-warm-pool.md](docs/adr/0006-warm-pool.md).
- The AWS Load Balancer Controller IAM role is created. The controller Deployment is not applied.

## Open spikes

See [docs/spikes.md](docs/spikes.md).

1. Claude Code or Codex against the LLM gateway and a local vLLM or SGLang endpoint.
2. gVisor versus Kata for Docker-in-sandbox. Phase 1 does not grant `SYS_ADMIN`, `NET_ADMIN`, or `NET_RAW`.
3. TLS interception at the egress proxy so a CLI that dials `https://api.github.com` still gets a swapped credential.
