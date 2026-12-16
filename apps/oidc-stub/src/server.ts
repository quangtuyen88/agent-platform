import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { createHash, randomBytes } from "node:crypto";
import { createIssuer } from "./issuer.ts";

const port = Number(process.env.PORT ?? 3200);
const issuerUrl = process.env.OIDC_ISSUER ?? `http://127.0.0.1:${port}`;
const codes = new Map<string, { sub: string; name: string; nonce: string; challenge: string }>();

const issuer = await createIssuer(issuerUrl);

function send(res: ServerResponse, status: number, body: unknown, type = "application/json") {
  const raw = typeof body === "string" ? body : JSON.stringify(body);
  res.writeHead(status, { "content-type": type });
  res.end(raw);
}

async function readBody(req: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) chunks.push(chunk as Buffer);
  return Buffer.concat(chunks).toString("utf8");
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url ?? "/", issuerUrl);
  if (url.pathname === "/healthz") {
    send(res, 200, "ok", "text/plain");
    return;
  }
  if (url.pathname === "/.well-known/openid-configuration") {
    send(res, 200, {
      issuer: issuerUrl,
      authorization_endpoint: `${issuerUrl}/authorize`,
      token_endpoint: `${issuerUrl}/token`,
      jwks_uri: `${issuerUrl}/jwks`,
      response_types_supported: ["code"],
      subject_types_supported: ["public"],
      id_token_signing_alg_values_supported: ["RS256"],
    });
    return;
  }
  if (url.pathname === "/jwks") {
    send(res, 200, issuer.publicJwks);
    return;
  }
  if (url.pathname === "/authorize") {
    const sub = url.searchParams.get("login_hint") || "dev-user";
    const code = randomBytes(16).toString("hex");
    codes.set(code, {
      sub,
      name: sub,
      nonce: url.searchParams.get("nonce") || "",
      challenge: url.searchParams.get("code_challenge") || "",
    });
    const redirect = new URL(url.searchParams.get("redirect_uri") || "/");
    redirect.searchParams.set("code", code);
    redirect.searchParams.set("state", url.searchParams.get("state") || "");
    res.writeHead(302, { location: redirect.toString() });
    res.end();
    return;
  }
  if (url.pathname === "/token" && req.method === "POST") {
    const raw = await readBody(req);
    const params = new URLSearchParams(raw);
    const code = params.get("code") || "";
    const user = codes.get(code);
    if (!user) {
      send(res, 400, { error: "invalid_grant" });
      return;
    }
    if (user.challenge) {
      const verifier = params.get("code_verifier") || "";
      const got = createHash("sha256").update(verifier).digest("base64url");
      if (got !== user.challenge) {
        send(res, 400, { error: "invalid_grant" });
        return;
      }
    }
    codes.delete(code);
    const idToken = await issuer.sign({ sub: user.sub, name: user.name, email: `${user.sub}@example.internal`, nonce: user.nonce });
    send(res, 200, { access_token: idToken, id_token: idToken, token_type: "Bearer", expires_in: 28800 });
    return;
  }
  send(res, 404, { error: "not_found" });
});

server.listen(port, () => {
  console.log(`oidc stub listening on ${port}`);
});
