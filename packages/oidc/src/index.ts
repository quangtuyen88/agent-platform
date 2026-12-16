import { createHash, randomBytes } from "node:crypto";

export interface AuthRequest {
  state: string;
  nonce: string;
  verifier: string;
  challenge: string;
}

export function createAuthRequest(): AuthRequest {
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  return {
    state: randomBytes(16).toString("hex"),
    nonce: randomBytes(16).toString("hex"),
    verifier,
    challenge,
  };
}

export function authorizationUrl(issuer: string, redirectUri: string, request: AuthRequest): string {
  const url = new URL("/authorize", issuer.endsWith("/") ? issuer : `${issuer}/`);
  url.searchParams.set("client_id", "web");
  url.searchParams.set("response_type", "code");
  url.searchParams.set("scope", "openid profile email");
  url.searchParams.set("redirect_uri", redirectUri);
  url.searchParams.set("state", request.state);
  url.searchParams.set("nonce", request.nonce);
  url.searchParams.set("code_challenge", request.challenge);
  url.searchParams.set("code_challenge_method", "S256");
  return url.toString();
}

export async function exchangeCode(input: {
  issuer: string;
  redirectUri: string;
  code: string;
  verifier: string;
  expectedState: string;
  actualState: string;
  fetchImpl?: typeof fetch;
}): Promise<{ idToken: string }> {
  if (input.actualState === "" || input.actualState !== input.expectedState) {
    throw new Error("oidc state mismatch");
  }
  const fetchImpl = input.fetchImpl ?? fetch;
  const response = await fetchImpl(`${input.issuer.replace(/\/$/, "")}/token`, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code: input.code,
      client_id: "web",
      redirect_uri: input.redirectUri,
      code_verifier: input.verifier,
    }),
  });
  if (!response.ok) throw new Error("token exchange failed");
  const body = (await response.json()) as { id_token?: string };
  if (!body.id_token) throw new Error("no id_token");
  return { idToken: body.id_token };
}
