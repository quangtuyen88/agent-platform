#!/usr/bin/env bash
# End-to-end: fake Claude in an agent-sandbox Sandbox opens a pull request
# through the egress proxy against mock GitHub. The sandbox pod must not
# contain the proxy's GitHub token.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

CLUSTER="${CLUSTER:-agent-platform}"
SESSION="${SESSION:-11111111-1111-4111-8111-111111111111}"
KUBECONFIG="${KUBECONFIG:-/tmp/agent-platform.kubeconfig}"
export KUBECONFIG
TOKEN="kind-fixture-token"

if ! docker info >/dev/null 2>&1; then
  echo "docker is not reachable; try sudo" >&2
  exit 1
fi

echo "building images"
docker build -f services/egress-proxy/Dockerfile -t agent-platform/egress-proxy:e2e .
docker build -f services/llm-gateway/Dockerfile -t agent-platform/llm-gateway:e2e .
docker build -f services/trigger-engine/Dockerfile -t agent-platform/trigger-engine:e2e .
docker build -f tests/mock-github/Dockerfile -t agent-platform/mock-github:e2e .
docker build -f images/workspace-base/Dockerfile -t agent-platform/workspace-base:e2e .

if kind get clusters | grep -qx "$CLUSTER"; then
  kind delete cluster --name "$CLUSTER"
fi
kind create cluster --name "$CLUSTER" --config deploy/kind/cluster.yaml
kind get kubeconfig --name "$CLUSTER" >"$KUBECONFIG"
import_image() {
  docker save "$1" | docker exec -i "${CLUSTER}-control-plane" ctr --namespace=k8s.io images import -
}

import_image agent-platform/egress-proxy:e2e
import_image agent-platform/llm-gateway:e2e
import_image agent-platform/trigger-engine:e2e
import_image agent-platform/mock-github:e2e
import_image agent-platform/workspace-base:e2e
# The kind node often cannot reach registry.k8s.io. Import on the host first.
docker pull "registry.k8s.io/agent-sandbox/agent-sandbox-controller:${SANDBOX_VERSION:-v1.0.14}"
import_image "registry.k8s.io/agent-sandbox/agent-sandbox-controller:${SANDBOX_VERSION:-v1.0.14}"
docker pull envoyproxy/envoy:v1.32.3
import_image envoyproxy/envoy:v1.32.3

# kube-proxy balances multi-endpoint services with the iptables statistic match.
# Kernels without xt_statistic fail the whole iptables-restore, so ClusterIP,
# including DNS, never comes up. Kind starts two CoreDNS pods. One replica
# avoids that match. EKS kube-proxy is not affected.
kubectl -n kube-system scale deploy/coredns --replicas=1
kubectl -n kube-system delete pod -l k8s-app=kube-proxy --wait=true
kubectl -n kube-system rollout status ds/kube-proxy --timeout=90s

echo "installing agent-sandbox ${SANDBOX_VERSION:-v1.0.14}"
kubectl apply -f "https://github.com/kubernetes-sigs/agent-sandbox/releases/download/${SANDBOX_VERSION:-v1.0.14}/sandbox.yaml"
kubectl -n agent-sandbox-system rollout status deploy/agent-sandbox-controller --timeout=240s

helm template agent-platform deploy/helm/agent-platform \
  -f deploy/helm/agent-platform/values-kind.yaml \
  --set images.egressProxy=agent-platform/egress-proxy:e2e \
  --set images.llmGateway=agent-platform/llm-gateway:e2e \
  --set images.triggerEngine=agent-platform/trigger-engine:e2e \
  --set images.mockGithub=agent-platform/mock-github:e2e \
  --set images.workspace=agent-platform/workspace-base:e2e \
  --set llmGateway.enabled=true \
  --set llmGateway.localModelMode=mock \
  --set llmGateway.maskPII=true \
  --set triggerEngine.enabled=true \
  | kubectl apply -f -

kubectl -n agent-platform rollout status deploy/egress-proxy --timeout=180s
kubectl -n agent-platform rollout status deploy/mock-github --timeout=180s
kubectl -n agent-platform rollout status deploy/llm-gateway --timeout=180s
kubectl -n agent-platform rollout status deploy/trigger-engine --timeout=180s

go build -o /tmp/sandbox-launcher ./services/sandbox-launcher
cat >/tmp/agent-platform-session.json <<EOF
{
  "sessionId": "${SESSION}",
  "namespace": "sandboxes",
  "repo": "acme/app",
  "task": "fix the typo in the readme",
  "infoClass": "internal",
  "image": "agent-platform/workspace-base:e2e",
  "runtime": "fake",
  "runtimeClassName": "",
  "ttlSeconds": 600,
  "relay": "sidecar",
  "proxyServiceDns": "egress-proxy.agent-platform.svc.cluster.local",
  "resources": {"cpu": "200m", "memory": "256Mi", "ephemeralStorage": "1Gi"}
}
EOF

/tmp/sandbox-launcher apply --file /tmp/agent-platform-session.json

echo "waiting for the agent to open a pull request"
ok=0
for _ in $(seq 1 60); do
  if kubectl -n sandboxes logs -l agent-platform.io/session-id="$SESSION" -c agent --tail=50 2>/dev/null | grep -q "pr_status=201"; then
    ok=1
    break
  fi
  sleep 3
done
kubectl -n sandboxes logs -l agent-platform.io/session-id="$SESSION" -c agent --tail=80 || true
if [ "$ok" != "1" ]; then
  echo "agent did not report pr_status=201" >&2
  kubectl -n sandboxes describe pod -l agent-platform.io/session-id="$SESSION" || true
  exit 1
fi

logs="$(kubectl -n sandboxes logs -l agent-platform.io/session-id="$SESSION" -c agent)"
echo "$logs" | grep -q "deny_status=403"
echo "$logs" | grep -q "commit="

kubectl -n agent-platform port-forward svc/mock-github 18080:8080 >/tmp/mock-pf.log 2>&1 &
pf=$!
trap 'kill $pf >/dev/null 2>&1 || true' EXIT
for _ in $(seq 1 20); do
  if curl -sf http://127.0.0.1:18080/healthz >/dev/null; then
    break
  fi
  sleep 0.5
done
pulls="$(curl -sf http://127.0.0.1:18080/__test/pulls)"
echo "$pulls" | grep -q "acme"
echo "$pulls" | grep -q "agent/${SESSION}"

pod_yaml="$(kubectl -n sandboxes get pod -l agent-platform.io/session-id="$SESSION" -o yaml)"
if echo "$pod_yaml" | grep -q "$TOKEN"; then
  echo "sandbox pod contains the proxy token" >&2
  exit 1
fi
if echo "$pod_yaml" | grep -q "placeholder"; then
  echo "placeholder key is present"
else
  echo "expected placeholder API key in the sandbox" >&2
  exit 1
fi

echo "approval, confidential route, CEL, takeover"
kubectl -n agent-platform port-forward deploy/egress-proxy 18081:8080 >/tmp/egress-pf.log 2>&1 &
epf=$!
kubectl -n agent-platform port-forward deploy/llm-gateway 18082:8081 >/tmp/llm-pf.log 2>&1 &
lpf=$!
kubectl -n agent-platform port-forward deploy/trigger-engine 18083:8083 >/tmp/trigger-pf.log 2>&1 &
tpf=$!
trap 'kill $pf $epf $lpf $tpf >/dev/null 2>&1 || true' EXIT
for _ in $(seq 1 30); do
  if curl -sf http://127.0.0.1:18081/healthz >/dev/null && curl -sf http://127.0.0.1:18082/healthz >/dev/null && curl -sf http://127.0.0.1:18083/healthz >/dev/null; then
    break
  fi
  sleep 0.5
done
probe="$(curl -s -o /tmp/probe.json -w '%{http_code}' -H "X-Session-Id: ${SESSION}" "http://127.0.0.1:18081/deny-probe?host=hooks.example.com")"
grep -q request_egress /tmp/probe.json
test "$probe" = "403"
approval="$(curl -sf -X POST http://127.0.0.1:18081/internal/egress-requests \
  -H "Authorization: Bearer ${TOKEN}" \
  -H 'content-type: application/json' \
  -d "{\"session_id\":\"${SESSION}\",\"host\":\"hooks.example.com\",\"port\":443,\"method\":\"GET\",\"path_prefix\":\"/\",\"agent_reason\":\"please\"}")"
aid="$(printf '%s' "$approval" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')"
test -n "$aid"
curl -sf -X POST "http://127.0.0.1:18081/internal/approvals/${aid}/decision" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H 'content-type: application/json' \
  -d '{"status":"approved","decided_by":"ada"}' >/tmp/decision.json
curl -sf -H "X-Session-Id: ${SESSION}" "http://127.0.0.1:18081/deny-probe?host=hooks.example.com" | grep -q '"allow":true'
conf="$(curl -s -o /tmp/conf.json -w '%{http_code}' -X POST http://127.0.0.1:18082/internal/llm/complete -H 'content-type: application/json' -d '{"info_class":"confidential","model":"vllm","prompt":"payroll ada@example.com"}')"
test "$conf" = "200"
grep -q '"route":"local"' /tmp/conf.json
blocked="$(curl -s -o /tmp/blocked.json -w '%{http_code}' -X POST http://127.0.0.1:18082/internal/llm/authorize -H 'content-type: application/json' -d '{"info_class":"confidential","model":"claude-sonnet"}')"
test "$blocked" = "403"
cat >/tmp/cel.json <<'EOF'
{"cel":"event.label.name == \"flaky-test\"","event":{"label":{"name":"flaky-test"}}}
EOF
curl -sf -X POST http://127.0.0.1:18083/v1/triggers/test -H 'content-type: application/json' --data @/tmp/cel.json | grep -q '"matched":true'
cat >/tmp/badcel.json <<'EOF'
{"cel":"event.??","event":{}}
EOF
code="$(curl -s -o /tmp/badcel.out -w '%{http_code}' -X POST http://127.0.0.1:18083/v1/triggers/test -H 'content-type: application/json' --data @/tmp/badcel.json)"
test "$code" = "400"
if [ ! -d node_modules/@agent-platform/policy ]; then
  npm install --ignore-scripts --workspace @agent-platform/session --workspace @agent-platform/policy
fi
node --experimental-strip-types --test packages/session/src/session.test.ts
go test ./internal/trigger/ ./internal/pentest/ ./internal/egress/ ./internal/profiles/ ./internal/launcher/ ./internal/webhooks/ ./internal/llmgateway/
echo "e2e ok"
