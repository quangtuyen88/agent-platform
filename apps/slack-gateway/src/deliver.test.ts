import assert from "node:assert/strict";
import test from "node:test";
import { approvalBlocks, postSlackMessage } from "./deliver.ts";

test("slack delivery posts to chat.postMessage and surfaces the API error", async () => {
  let seen = "";
  const sent = await postSlackMessage({
    token: "xoxb-test-token",
    message: { channel: "C1", threadTs: "1.2", text: "pull request ready" },
    async fetchImpl(_url, init) {
      seen = String(init?.body);
      return new Response(JSON.stringify({ ok: true, ts: "1.3" }), { status: 200 });
    },
  });
  assert.equal(sent.ts, "1.3");
  assert.match(seen, /pull request ready/);
  const blocks = approvalBlocks("ap-1", "sess-1", "host hooks.example.com");
  const encoded = JSON.stringify(blocks);
  assert.equal(encoded.includes("approval_approve"), true);
  assert.equal(encoded.includes("sess-1"), true);
  await assert.rejects(() => postSlackMessage({
    token: "xoxb-test-token",
    message: { channel: "C1", text: "no" },
    async fetchImpl() {
      return new Response(JSON.stringify({ ok: false, error: "channel_not_found" }), { status: 200 });
    },
  }), /channel_not_found/);
});
