# ADR 0007: Confidential sessions use an in-VPC model

## Status

Accepted

## Context

Phase 1 allowed only the `internal` class and sent model traffic to an approved external host. Confidential data cannot leave the VPC, and a class must not be lowered once a session has seen the higher data.

## Decision

`internal` and `confidential` are both enabled. Unknown classes still fail closed. `llm-gateway` routes `confidential` only to `vllm` or `sglang`. A request for an external model is denied even if an allowlist row names that host. `internal` may use the approved external route.

A raise is owner-approved and moves only upward. The database trigger `sessions_no_downgrade` rejects a downward update and increments `connection_generation` on a real raise. The proxy returns that generation on an approval decision. It does not close sockets that are already open. See FEATURES.md S9.

Optional PII masking runs only on the external route. `MASK_PII=1` tokenizes with the local recognizer or with Microsoft Presidio when `PRESIDIO_URL` is set, sends the tokens, and restores the original values in the response. The confidential local route is not masked, because the prompt stays in the VPC. The token vault is not logged.

## Consequences

`deploy/helm/vllm` schedules the model on nodes tainted `agent-platform.io/gpu=true`. `deploy/terraform/nodes.tf` defines that node group from the EKS NVIDIA AMI and does not give it a public route. `deploy/helm/presidio` is the analyzer. Neither chart is applied by `terraform validate` or by kind.
