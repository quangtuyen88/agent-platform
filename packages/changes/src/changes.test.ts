import assert from "node:assert/strict";
import test from "node:test";
import { loadChanges } from "./index.ts";

test("changes loads the diff and the commit status", async () => {
  const urls: string[] = [];
  const changes = await loadChanges({
    prUrl: "https://github.com/acme/app/pull/7",
    apiBase: "https://api.github.com",
    async fetchImpl(url) {
      urls.push(String(url));
      if (String(url).endsWith("/pulls/7")) return new Response(JSON.stringify({ head: { sha: "abc" } }));
      if (String(url).endsWith("/files")) return new Response(JSON.stringify([{ filename: "a.go", status: "modified", patch: "@@" }]));
      return new Response(JSON.stringify({ state: "success", statuses: [{ context: "ci", state: "success" }] }));
    },
  });
  assert.equal(changes.files[0]?.filename, "a.go");
  assert.equal(changes.files[0]?.patch, "@@");
  assert.equal(changes.ci.state, "success");
  assert.equal(changes.ci.statuses[0]?.context, "ci");
  assert.equal(urls.length, 3);
  const empty = await loadChanges({ prUrl: null, async fetchImpl() { throw new Error("should not fetch"); } });
  assert.deepEqual(empty.files, []);
});
