import assert from "node:assert/strict";
import { createServer } from "node:http";
import test from "node:test";
import { forwardDecision, openEgressRequest } from "./proxy-grant.ts";

test("an approval opens on the proxy and a decision updates the allowlist generation", async () => {
  const server = createServer((req, res) => {
    if (req.url === "/internal/egress-requests") {
      res.writeHead(201, { "content-type": "application/json" });
      res.end(JSON.stringify({ id: "appr-1", status: "pending" }));
      return;
    }
    if (req.url === "/internal/approvals/appr-1/decision") {
      res.writeHead(200, { "content-type": "application/json", "x-connection-generation": "2" });
      res.end(JSON.stringify({ id: "appr-1", status: "approved" }));
      return;
    }
    res.writeHead(404);
    res.end();
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  if (address === null || typeof address === "string") throw new Error("no port");
  const base = `http://127.0.0.1:${address.port}`;
  const opened = await openEgressRequest({
    proxyBase: base,
    token: "test-token",
    sessionId: "sess",
    host: "hooks.example.com",
    port: 443,
    method: "GET",
    pathPrefix: "/",
    agentReason: "please, this must not score risk",
  });
  assert.equal(opened.id, "appr-1");
  const decided = await forwardDecision({
    proxyBase: base,
    token: "test-token",
    approvalId: opened.id,
    status: "approved",
    decidedBy: "ada",
  });
  assert.equal(decided.generation, "2");
  await new Promise<void>((resolve, reject) => server.close((err) => (err ? reject(err) : resolve())));
});
