import assert from "node:assert/strict";
import test from "node:test";
import { proxyPreview } from "./index.ts";

test("preview proxy stays on the session upstream", async () => {
  let seen = "";
  const result = await proxyPreview({
    baseUrl: "http://preview.internal",
    path: "/app",
    async fetchImpl(url) {
      seen = String(url);
      return new Response("hello", { status: 200 });
    },
  });
  assert.equal(seen, "http://preview.internal/app");
  assert.equal(result.body, "hello");
  await assert.rejects(() => proxyPreview({ baseUrl: "http://preview.internal", path: "/../secret" }));
});
