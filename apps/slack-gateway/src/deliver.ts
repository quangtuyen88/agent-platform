export interface SlackMessage {
  channel: string;
  threadTs?: string;
  text: string;
  blocks?: unknown[];
}

export async function postSlackMessage(input: {
  token: string;
  message: SlackMessage;
  fetchImpl?: typeof fetch;
  endpoint?: string;
}): Promise<{ delivered: true; ts: string }> {
  if (!input.token || input.token === "xoxb-dev") {
    throw new Error("SLACK_BOT_TOKEN is required for delivery");
  }
  const fetchImpl = input.fetchImpl ?? fetch;
  const response = await fetchImpl(input.endpoint ?? "https://slack.com/api/chat.postMessage", {
    method: "POST",
    headers: {
      authorization: `Bearer ${input.token}`,
      "content-type": "application/json; charset=utf-8",
    },
    body: JSON.stringify({
      channel: input.message.channel,
      thread_ts: input.message.threadTs,
      text: input.message.text,
      blocks: input.message.blocks,
    }),
  });
  const body = (await response.json()) as { ok?: boolean; ts?: string; error?: string };
  if (!response.ok || !body.ok || !body.ts) {
    throw new Error(body.error || "slack delivery failed");
  }
  return { delivered: true, ts: body.ts };
}

export function approvalBlocks(approvalId: string, sessionId: string, summary: string): unknown[] {
  const value = JSON.stringify({ approvalId, sessionId });
  return [
    { type: "section", text: { type: "mrkdwn", text: summary } },
    {
      type: "actions",
      elements: [
        { type: "button", action_id: "approval_approve", value, text: { type: "plain_text", text: "Approve" } },
        { type: "button", action_id: "approval_deny", value, text: { type: "plain_text", text: "Deny" } },
      ],
    },
  ];
}
