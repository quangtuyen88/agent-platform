# ADR 0002: agent-sandbox Sandbox CRD instead of a hand-rolled Workspace operator

## Status

Accepted

## Context

The spec shows a `Workspace` CRD (`agents.example.internal/v1alpha1`). The sandboxing deck and `kubernetes-sigs/agent-sandbox` v1.0.14 already model a singleton stateful agent pod: stable name, `shutdownTime`, `shutdownPolicy`, `restartPolicy: Never`, and an optional warm pool.

## Decision

Phase 1 creates `agents.x-k8s.io/v1beta1` `Sandbox` objects. The launcher is a client of that CRD, not a controller. The database still has a `workspaces` table; the object name is `sb-{sessionId}`.

Adopted from the deck:

- `runtimeClassName: gvisor` on EKS. Kind leaves it empty and runs runc.
- `restartPolicy: Never`.
- Resource limits cpu `2`, memory `8Gi`, ephemeral-storage `20Gi` on EKS. Kind uses a smaller set.
- TTL is `shutdownTime = now + ttl` and `shutdownPolicy: Delete`. The default TTL is 4 hours. That is a lifecycle setting, not a 24 hour product cap.
- `failedPodPolicy: Retain`.
- `spec.service: false`.
- `automountServiceAccountToken: false`.

Not adopted:

- `securityContext.capabilities.add: [SYS_ADMIN, NET_ADMIN, NET_RAW]`. Those capabilities weaken the sandbox. They belong to the Docker-in-sandbox spike, not Phase 1. Every container drops all capabilities.
- `networkPolicyManagement: Managed`. The controller's managed default allows public egress. Templates set `Unmanaged`. This chart owns the NetworkPolicy.
- GKE Pod Snapshots. Production is EKS.

The fake agent sleeps after it prints the pull-request status. A `Sandbox` whose container exits 0 can be recreated by the controller while the object is still `Running`. The workflow deletes the Sandbox in a non-cancellable final step.
