export default function LoginPage() {
  const issuer = process.env.OIDC_ISSUER ?? "http://127.0.0.1:3200";
  const redirectUri = process.env.WEB_ORIGIN ?? "http://127.0.0.1:3000";
  const href = `${issuer.replace(/\/$/, "")}/authorize?client_id=web&response_type=code&redirect_uri=${encodeURIComponent(`${redirectUri}/api/auth/callback`)}&state=dev&login_hint=ada`;
  return (
    <section className="mx-auto max-w-md rounded-lg border border-stone-200 bg-white p-8">
      <h1 className="text-2xl font-semibold">Sign in</h1>
      <p className="mt-2 text-sm text-stone-600">
        Development uses the OIDC stub. Production points OIDC_ISSUER at the company identity provider.
      </p>
      <a href={href} className="mt-6 inline-block rounded-md bg-stone-900 px-4 py-2 text-sm font-medium text-white">
        Continue
      </a>
    </section>
  );
}
