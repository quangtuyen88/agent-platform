# ADR 0009: OIDC authorization code with PKCE

## Status

Accepted

## Context

Phase 1 exchanged a code with the local issuer and did not bind the browser to that exchange. A production identity provider needs the authorization-code flow with PKCE, a nonce, and a JWKS check.

## Decision

`/api/auth/start` creates a S256 challenge, a state, and a nonce, stores them in HttpOnly cookies, and redirects to the issuer. `/api/auth/callback` checks the state, sends the verifier, and checks the ID token audience `web`, the issuer, and the nonce against the issuer JWKS.

`apps/oidc-stub` remains the local issuer. It stores the challenge and refuses a token request whose verifier does not match. Production sets `OIDC_ISSUER` to the company IdP. The stub is not deployed there.

Slack delivery uses `chat.postMessage` when `SLACK_BOT_TOKEN` is a real token. `SLACK_DEV_MODE=1` or a missing token logs the text and returns `delivered: false`. Approval messages add Approve and Deny buttons. The button value is JSON with the approval id and the session id.

## Consequences

The local login path is the same code as production. The only switch is the issuer URL and the client secret, which is not committed.
