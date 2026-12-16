"use client";

import { FormEvent, useState } from "react";

export default function ApprovalsPage() {
  const [sessionId, setSessionId] = useState("");
  const [host, setHost] = useState("hooks.example.com");
  const [agentReason, setAgentReason] = useState("");
  const [approvalId, setApprovalId] = useState("");
  const [result, setResult] = useState("");

  async function onRequest(event: FormEvent) {
    event.preventDefault();
    const response = await fetch("/api/approvals", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ sessionId, kind: "egress", host, port: 443, agentReason }),
    });
    const body = (await response.json()) as { id?: string; status?: string; error?: string; reasonUsedForRisk?: boolean; agentReason?: string };
    if (!response.ok) {
      setResult(body.error || "failed");
      return;
    }
    setApprovalId(body.id ?? "");
    setResult(`${body.status}; reason used for risk=${String(body.reasonUsedForRisk)}; agent wrote: ${body.agentReason || "(empty)"}`);
  }

  async function decide(status: "approved" | "denied") {
    const response = await fetch("/api/approvals/decision", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ approvalId, sessionId, status, kind: "egress" }),
    });
    const body = (await response.json()) as { status?: string; generation?: string; error?: string };
    setResult(response.ok ? `${body.status}; connection generation ${body.generation || "unchanged"}` : body.error || "failed");
  }

  return (
    <form onSubmit={(event) => void onRequest(event)} className="max-w-lg rounded-lg border border-stone-200 bg-white p-6">
      <h1 className="text-xl font-semibold">Approvals</h1>
      <p className="mt-2 text-sm text-stone-600">
        A pending egress request is shown with the agent&apos;s own words. Approve or deny here, or from the Slack buttons. The written reason is not scored.
      </p>
      <label className="mt-4 block text-sm" htmlFor="session">Session</label>
      <input id="session" value={sessionId} onChange={(event) => setSessionId(event.target.value)} className="mt-1 w-full rounded-md border border-stone-300 px-3 py-2 text-sm" required />
      <label className="mt-4 block text-sm" htmlFor="host">Host</label>
      <input id="host" value={host} onChange={(event) => setHost(event.target.value)} className="mt-1 w-full rounded-md border border-stone-300 px-3 py-2 text-sm" required />
      <label className="mt-4 block text-sm" htmlFor="reason">Agent reason (displayed only)</label>
      <textarea id="reason" value={agentReason} onChange={(event) => setAgentReason(event.target.value)} className="mt-1 w-full rounded-md border border-stone-300 px-3 py-2 text-sm" rows={3} />
      <button className="mt-4 rounded-md bg-stone-900 px-3 py-2 text-sm text-white" type="submit">Request egress</button>
      {approvalId ? (
        <div className="mt-4 flex gap-2">
          <button type="button" onClick={() => void decide("approved")} className="rounded-md bg-stone-900 px-3 py-2 text-sm text-white">Approve</button>
          <button type="button" onClick={() => void decide("denied")} className="rounded-md border border-stone-300 px-3 py-2 text-sm">Deny</button>
        </div>
      ) : null}
      {result ? <p className="mt-3 text-sm">{result}</p> : null}
    </form>
  );
}
