import { authorizationUrl, createAuthRequest } from "@agent-platform/oidc";

export const runtime = "nodejs";

export function GET(request: Request) {
  const issuer = process.env.OIDC_ISSUER ?? "http://127.0.0.1:3200";
  const origin = process.env.WEB_ORIGIN ?? new URL(request.url).origin;
  const auth = createAuthRequest();
  const location = authorizationUrl(issuer, `${origin}/api/auth/callback`, auth);
  const secure = origin.startsWith("https://") ? "; Secure" : "";
  const cookie = (name: string, value: string) => `${name}=${encodeURIComponent(value)}; Path=/; HttpOnly; SameSite=Lax; Max-Age=600${secure}`;
  return new Response(null, {
    status: 302,
    headers: [
      ["location", location],
      ["set-cookie", cookie("ap_oidc_state", auth.state)],
      ["set-cookie", cookie("ap_oidc_verifier", auth.verifier)],
      ["set-cookie", cookie("ap_oidc_nonce", auth.nonce)],
    ],
  });
}
