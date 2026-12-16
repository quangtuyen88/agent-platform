import { createRemoteJWKSet, jwtVerify } from "jose";
import { exchangeCode } from "@agent-platform/oidc";

export const runtime = "nodejs";

function cookie(header: string, name: string): string {
  for (const part of header.split(";")) {
    const [key, ...rest] = part.trim().split("=");
    if (key === name) return decodeURIComponent(rest.join("="));
  }
  return "";
}

export async function GET(request: Request) {
  const url = new URL(request.url);
  const code = url.searchParams.get("code") ?? "";
  const state = url.searchParams.get("state") ?? "";
  const issuer = process.env.OIDC_ISSUER;
  const origin = process.env.WEB_ORIGIN ?? url.origin;
  const header = request.headers.get("cookie") ?? "";
  if (!code || !issuer) return Response.json({ error: "missing code or issuer" }, { status: 400 });
  try {
    const exchanged = await exchangeCode({
      issuer,
      redirectUri: `${origin}/api/auth/callback`,
      code,
      verifier: cookie(header, "ap_oidc_verifier"),
      expectedState: cookie(header, "ap_oidc_state"),
      actualState: state,
    });
    const jwks = createRemoteJWKSet(new URL(`${issuer.replace(/\/$/, "")}/jwks`));
    const { payload } = await jwtVerify(exchanged.idToken, jwks, { issuer, audience: "web" });
    if (payload.nonce !== cookie(header, "ap_oidc_nonce")) {
      return Response.json({ error: "nonce mismatch" }, { status: 401 });
    }
    const secure = origin.startsWith("https://") ? "; Secure" : "";
    return new Response(null, {
      status: 302,
      headers: {
        location: "/sessions",
        "set-cookie": `ap_id_token=${encodeURIComponent(exchanged.idToken)}; Path=/; HttpOnly; SameSite=Lax${secure}`,
      },
    });
  } catch (err) {
    const message = err instanceof Error ? err.message : "token exchange failed";
    return Response.json({ error: message }, { status: 401 });
  }
}
