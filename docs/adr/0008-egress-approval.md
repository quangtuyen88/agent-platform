# ADR 0008: Egress approval is a human decision

## Status

Accepted

## Context

A denied destination has to tell the agent how to ask, and a person has to approve the destination. The text the agent writes is shown to that person. It is not an input to the risk decision.

## Decision

`riskStatus` and `approval.Open` take the structured fields only: kind, host, port, method, path, and class. The reason is stored and rendered.

The proxy keeps the pending grant. `POST /internal/egress-requests` opens it. `POST /internal/approvals/{id}/decision` approves or denies it and, on approval, adds the destination for that session. A confidential session still cannot be granted an external model host.

The web page and the Slack Approve and Deny buttons call the same decision. When `EGRESS_PROXY_URL` is set, the web process forwards the decision to the proxy and then signals Temporal `approval_decided`. The workflow waits in `waiting_approval` until that signal. Kind exercises the proxy endpoints directly.

## Consequences

The proxy book is in memory. A proxy restart drops grants that have not been written to `egress_rules`. The web event log is the audit of the decision.
