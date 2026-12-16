export async function openEgressRequest(input: {
  proxyBase: string;
  token: string;
  sessionId: string;
  host: string;
  port: number;
  method: string;
  pathPrefix: string;
  agentReason: string;
  fetchImpl?: typeof fetch;
}): Promise<{ id: string }> {
  const fetchImpl = input.fetchImpl ?? fetch;
  const response = await fetchImpl(`${input.proxyBase.replace(/\/$/, "")}/internal/egress-requests`, {
    method: "POST",
    headers: {
      authorization: `Bearer ${input.token}`,
      "content-type": "application/json",
    },
    body: JSON.stringify({
      session_id: input.sessionId,
      host: input.host,
      port: input.port,
      method: input.method,
      path_prefix: input.pathPrefix,
      kind: "egress",
      agent_reason: input.agentReason,
    }),
  });
  const body = (await response.json()) as { id?: string; error?: string };
  if (!response.ok || !body.id) throw new Error(body.error || "egress request was not opened");
  return { id: body.id };
}

export async function forwardDecision(input: {
  proxyBase: string;
  token: string;
  approvalId: string;
  status: "approved" | "denied";
  decidedBy: string;
  fetchImpl?: typeof fetch;
}): Promise<{ generation: string }> {
  const fetchImpl = input.fetchImpl ?? fetch;
  const response = await fetchImpl(
    `${input.proxyBase.replace(/\/$/, "")}/internal/approvals/${encodeURIComponent(input.approvalId)}/decision`,
    {
      method: "POST",
      headers: {
        authorization: `Bearer ${input.token}`,
        "content-type": "application/json",
      },
      body: JSON.stringify({ status: input.status, decided_by: input.decidedBy }),
    },
  );
  if (!response.ok) {
    const body = (await response.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error || "proxy rejected the decision");
  }
  return { generation: response.headers.get("x-connection-generation") ?? "" };
}
