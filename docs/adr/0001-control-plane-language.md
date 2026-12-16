# ADR 0001: TypeScript for the session plane, Go for the data plane

## Status

Accepted

## Context

Phase 1 needs a session API, a Temporal workflow, Slack and web entrypoints, and a credential proxy that must not leak secrets into a sandbox. The design spec is written as TypeScript around Temporal and Next.js. The proxy, the Kubernetes launcher, and the model-route check sit on request paths where a small static binary and `client-go` are a better fit.

## Decision

- TypeScript for the web app, Slack gateway, OIDC stub, session domain, policy lock shared with the API, and the Temporal worker.
- Go for the egress proxy, the LLM route check, the sandbox launcher, and the mock GitHub used in tests. One module, `github.com/agent-platform/agent-platform`.

The information-class lock exists in both languages. Flipping a YAML flag does not enable `confidential` while the Phase 1 code lock is in place.

## Consequences

Two test runners (`go test` and `node --test`). Shared policy files under `usecases/_policy` and `deploy/egress` are the contract between them. A later phase can move the TypeScript policy check behind the Go proxy only; it must not drop the code lock.
