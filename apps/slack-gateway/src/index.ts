import { App, ExpressReceiver } from "@slack/bolt";
import { approvalBlocks, postSlackMessage } from "./deliver";
import { parseRepo, taskFromMention } from "./parse";

const port = Number(process.env.PORT ?? 3001);
const api = process.env.API_BASE_URL ?? "http://127.0.0.1:3000";
const internal = process.env.INTERNAL_API_TOKEN ?? "";
const dev = process.env.SLACK_DEV_MODE === "1";

const receiver = new ExpressReceiver({
  signingSecret: process.env.SLACK_SIGNING_SECRET || "dev-only-not-a-secret",
  endpoints: "/slack/events",
});

const app = new App({
  token: process.env.SLACK_BOT_TOKEN || "xoxb-dev",
  receiver,
});

app.event("app_mention", async ({ event, say }) => {
  await openFromSlack(event, say);
});

app.message(async ({ message, say }) => {
  if (message.channel_type !== "im" || message.subtype) return;
  await openFromSlack(message, say);
});

async function decideFromSlack(raw: string, status: "approved" | "denied", user: string): Promise<void> {
  const parsed = JSON.parse(raw) as { approvalId?: string; sessionId?: string };
  await fetch(`${api}/api/approvals/decision`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      authorization: `Bearer ${internal}`,
      "x-actor-slack": user,
    },
    body: JSON.stringify({ approvalId: parsed.approvalId, sessionId: parsed.sessionId, status, kind: "egress" }),
  });
}

app.action("approval_approve", async ({ ack, body, action }) => {
  await ack();
  const value = "value" in action ? String(action.value ?? "") : "";
  const user = "user" in body ? body.user.id : "";
  await decideFromSlack(value, "approved", user);
});

app.action("approval_deny", async ({ ack, body, action }) => {
  await ack();
  const value = "value" in action ? String(action.value ?? "") : "";
  const user = "user" in body ? body.user.id : "";
  await decideFromSlack(value, "denied", user);
});

async function openFromSlack(
  event: { text?: string; user?: string; channel: string; ts: string; thread_ts?: string },
  say: (msg: { text: string; thread_ts?: string }) => Promise<unknown>,
): Promise<void> {
  const text = event.text ?? "";
  const repo = parseRepo(text);
  const task = taskFromMention(text);
  const thread = event.thread_ts ?? event.ts;
  if (!repo || !task || !event.user) {
    await say({ text: "Send `repo:owner/name` and a task. Example: `repo:acme/app fix the typo`.", thread_ts: thread });
    return;
  }
  const response = await fetch(`${api}/api/sessions`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      authorization: `Bearer ${internal}`,
      "x-actor-slack": event.user,
    },
    body: JSON.stringify({
      repo,
      task,
      infoClass: "internal",
      triggerSource: "slack",
      slackThread: `${event.channel}:${thread}`,
    }),
  });
  const body = (await response.json().catch(() => ({}))) as { id?: string; guidance?: string; error?: string };
  if (!response.ok) {
    await say({ text: body.guidance || body.error || "Could not start a session.", thread_ts: thread });
    return;
  }
  await say({ text: `Session ${body.id} is queued. I will post the pull request link on this thread.`, thread_ts: thread });
}

receiver.router.post("/internal/notify", async (req, res) => {
  const header = req.headers.authorization;
  if (!internal || header !== `Bearer ${internal}`) {
    res.status(401).send("unauthorized");
    return;
  }
  const chunks: Buffer[] = [];
  for await (const chunk of req) chunks.push(chunk as Buffer);
  const body = JSON.parse(Buffer.concat(chunks).toString("utf8")) as {
    channel?: string;
    threadTs?: string;
    text?: string;
    approvalId?: string;
    sessionId?: string;
  };
  if (!body.channel || !body.text) {
    res.status(400).send("bad request");
    return;
  }
  if (dev || !process.env.SLACK_BOT_TOKEN) {
    console.log(`slack notify ${body.channel} ${body.threadTs ?? ""} ${body.text}`);
    res.status(202).json({ delivered: false, logged: true });
    return;
  }
  const sent = await postSlackMessage({
    token: process.env.SLACK_BOT_TOKEN,
    message: {
      channel: body.channel,
      threadTs: body.threadTs,
      text: body.text,
      blocks: body.approvalId && body.sessionId ? approvalBlocks(body.approvalId, body.sessionId, body.text) : undefined,
    },
  });
  res.status(202).json({ delivered: true, ts: sent.ts });
});

receiver.router.get("/healthz", (_req, res) => {
  res.status(200).send("ok");
});

void app.start(port).then(() => {
  console.log(`slack gateway listening on ${port}`);
});
