import assert from "node:assert/strict";
import test from "node:test";
import { createIssuer } from "./issuer.ts";

test("dev issuer signs a token the same issuer can verify", async () => {
  const issuer = await createIssuer("http://oidc.local");
  const token = await issuer.sign({ sub: "ada", name: "Ada" });
  const claims = await issuer.verify(token);
  assert.equal(claims.sub, "ada");
  assert.equal(typeof issuer.publicJwks.keys[0], "object");
});
