# ADR 0006: Warm pools do not carry per-session environment

## Status

Accepted

## Context

`agent-sandbox` can pre-create pods with `SandboxWarmPool` and bind them with `SandboxClaim`. A claim that sets `spec.env` does not adopt a warm pod; the controller cold-starts instead. The session task and session id have to be in the container environment in Phase 1.

## Decision

The launcher creates one cold `Sandbox` per session. Helm still renders a `SandboxTemplate` and a `SandboxWarmPool` when `warmPool.enabled` is true (it is, with one replica, in `values-eks.yaml`) so the workspace image can be pulled ahead of the first session. `internal/sandbox.Claim` builds a `SandboxClaim` with per-session env and rejects secret-looking values. The controller cold-starts that claim. The launcher does not submit it yet. See [0010](0010-gpu-alb-warm-env.md).

The template sets `networkPolicyManagement: Unmanaged`, drops all capabilities, and does not add `SYS_ADMIN`, `NET_ADMIN`, or `NET_RAW`.
