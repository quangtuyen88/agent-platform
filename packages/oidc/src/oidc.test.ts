import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import test from "node:test";
import { authorizationUrl, createAuthRequest, exchangeCode } from "./index.ts";

test("authorization request uses PKCE S256 and rejects a bad state", async () => {
  const request = createAuthRequest();
  const challenge = createHash("sha256").update(request.verifier).digest("base64url");
  assert.equal(request.challenge, challenge);
  const url = new URL(authorizationUrl("https://idp.example.com", "https://app.example.com/api/auth/callback", request));
  assert.equal(url.searchParams.get("code_challenge_method"), "S256");
  assert.equal(url.searchParams.get("code_challenge"), challenge);
  await assert.rejects(() => exchangeCode({
    issuer: "https://idp.example.com",
    redirectUri: "https://app.example.com/api/auth/callback",
    code: "c",
    verifier: request.verifier,
    expectedState: request.state,
    actualState: "other",
    async fetchImpl() {
      throw new Error("should not be called");
    },
  }), /state mismatch/);
  const exchanged = await exchangeCode({
    issuer: "https://idp.example.com",
    redirectUri: "https://app.example.com/api/auth/callback",
    code: "c",
    verifier: request.verifier,
    expectedState: request.state,
    actualState: request.state,
    async fetchImpl(_url, init) {
      const body = String(init?.body ?? "");
      assert.match(body, /code_verifier=/);
      return new Response(JSON.stringify({ id_token: "header.payload.sig" }), { status: 200 });
    },
  });
  assert.equal(exchanged.idToken, "header.payload.sig");
});
