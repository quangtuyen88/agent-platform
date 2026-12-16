import assert from "node:assert/strict";
import { createServer } from "node:http";
import test from "node:test";
import { callTool, listTools } from "./index.ts";
import { handle } from "./server.ts";

test("mcp tools follow the information class", () => {
  assert.equal(listTools("internal").includes("prod-logs-mcp"), false);
  assert.equal(listTools("confidential").includes("prod-logs-mcp"), true);
  assert.equal(callTool({ name: "prod-logs-mcp", infoClass: "internal" }).ok, false);
  const allowed = callTool({ name: "docs-mcp", infoClass: "internal" });
  assert.equal(allowed.ok, true);
});

test("mcp http denies a confidential tool to an internal session", async () => {
  const server = createServer(handle);
  await new Promise<void>((resolve) => server.listen(0, resolve));
  const address = server.address();
  if (address === null || typeof address === "string") throw new Error("no port");
  const denied = await fetch(`http://127.0.0.1:${address.port}/tools/call?info_class=internal`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ name: "prod-logs-mcp" }),
  });
  assert.equal(denied.status, 403);
  const listed = await fetch(`http://127.0.0.1:${address.port}/tools?info_class=confidential`);
  const body = (await listed.json()) as { tools: string[] };
  assert.equal(body.tools.includes("prod-logs-mcp"), true);
  await new Promise<void>((resolve, reject) => server.close((err) => (err ? reject(err) : resolve())));
});
