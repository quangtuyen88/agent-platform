# ADR 0004: Credentials are injected by the egress proxy, without TLS interception

## Status

Accepted

## Context

The spec's API sketch can return a credential to the caller. A sandbox that can read that response can exfiltrate it. Phase 1 also does not intercept CONNECT.

## Decision

The sandbox talks HTTP to an Envoy sidecar on `127.0.0.1:15001`. The sidecar reverse-proxies to the central egress proxy. The proxy maps:

- `/github/...` to logical host `api.github.com:443`
- `/llm/anthropic/...` to logical host `api.anthropic.com:443`

Allowlist match is exact host, port, method, and path prefix. GitHub paths must match `/repos/{owner}/{repo}`. Anything else is 403 with guidance. Redirects are not followed.

`/internal/egress/authorize` and `/internal/credentials/resolve` return a scheme and a secret reference. They do not return secret values. The proxy is the only process that reads Secrets Manager. It loads the GitHub App private key and OAuth client secret by secret id at startup, and it loads the Anthropic key or the user refresh token per request. The sandbox environment contains `ANTHROPIC_API_KEY=placeholder` and no GitHub token.

On EKS the proxy uses IRSA. Helm passes secret ids, not secret values. A local kind install uses a fixture token (`kind-fixture-token`) only on the proxy and the mock GitHub. The end-to-end test fails if that string appears in the sandbox pod spec.

TLS interception of CONNECT, so an agent can call `https://api.github.com` directly and still have the header injected, is an open spike.
