# Open spikes

These are not Phase 1. The code and the Terraform default leave them off.

## Claude Code against a local model endpoint

The sandbox image runs a fake `claude` that commits and opens a pull request through the proxy. `AGENT_RUNTIME=claude` execs `/usr/local/bin/claude-code` when that binary is baked into the image. It still receives `ANTHROPIC_API_KEY=placeholder` and `ANTHROPIC_BASE_URL` pointed at the proxy's `/llm/anthropic` prefix.

What is not proven: the real Claude Code CLI, Codex, or a GPU-backed vLLM/SGLang process. The gateway routes `confidential` to a local upstream and can answer from `LOCAL_MODEL_MODE=mock`. It does not hold a provider key. The Helm chart and the GPU node group are validated and not applied.

## gVisor and Kata for Docker-in-sandbox

Phase 1 drops all capabilities. The deck's `SYS_ADMIN`, `NET_ADMIN`, and `NET_RAW` are not granted, so a nested Docker daemon will not start.

gVisor on EKS is the AL2023 `runsc` install in the gVisor node group's launch template. Kind uses runc because kind nodes do not ship `runsc`.

Kata is the alternative for workloads that need a VM boundary and `/dev/kvm`. `enable_kata_bare_metal` defaults to false. The metal launch template stops before installing Kata. Turning it on is a separate change: pin the Kata packages, add a `RuntimeClass`, and decide whether nested containers are worth the capability set. Do not grant those capabilities on the gVisor pool to "make Docker work."

## TLS interception at the egress proxy

Phase 1 does not MITM `CONNECT`. Header injection works because the agent uses an explicit HTTP route through the Envoy sidecar. A real CLI that dials `https://api.github.com` itself would not pass the proxy and would have no credential.

A later design has to cover a private CA in the image, certificate pinning in the CLI, and what the proxy logs. Until that exists, the supported path is the sidecar route.
