import { createLocalJWKSet, exportJWK, generateKeyPair, jwtVerify, SignJWT, type JWTPayload } from "jose";

export interface DevIssuer {
  publicJwks: { keys: unknown[] };
  sign(claims: JWTPayload): Promise<string>;
  verify(token: string): Promise<JWTPayload>;
}

export async function createIssuer(issuer: string): Promise<DevIssuer> {
  const { privateKey, publicKey } = await generateKeyPair("RS256");
  const jwk = await exportJWK(publicKey);
  jwk.alg = "RS256";
  jwk.use = "sig";
  jwk.kid = "dev-oidc";
  const publicJwks = { keys: [jwk] };
  const keySet = createLocalJWKSet(publicJwks as { keys: [] });
  return {
    publicJwks,
    async sign(claims) {
      return new SignJWT(claims)
        .setProtectedHeader({ alg: "RS256", kid: "dev-oidc" })
        .setIssuer(issuer)
        .setAudience("web")
        .setIssuedAt()
        .setExpirationTime("8h")
        .sign(privateKey);
    },
    async verify(token) {
      const { payload } = await jwtVerify(token, keySet, { issuer, audience: "web" });
      return payload;
    },
  };
}
