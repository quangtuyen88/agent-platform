export const runtime = "nodejs";

export async function GET(request: Request) {
  const url = new URL(request.url);
  const code = url.searchParams.get("code");
  const issuer = process.env.OIDC_ISSUER;
  const origin = process.env.WEB_ORIGIN ?? url.origin;
  if (!code || !issuer) return Response.json({ error: "missing code or issuer" }, { status: 400 });
  const tokenRes = await fetch(`${issuer.replace(/\/$/, "")}/token`, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code,
      client_id: "web",
      redirect_uri: `${origin}/api/auth/callback`,
    }),
  });
  if (!tokenRes.ok) return Response.json({ error: "token exchange failed" }, { status: 401 });
  const body = (await tokenRes.json()) as { id_token?: string };
  if (!body.id_token) return Response.json({ error: "no id_token" }, { status: 401 });
  return new Response(null, {
    status: 302,
    headers: {
      location: "/sessions",
      "set-cookie": `ap_id_token=${encodeURIComponent(body.id_token)}; Path=/; HttpOnly; SameSite=Lax`,
    },
  });
}
