export default function LoginPage() {
  return (
    <section className="mx-auto max-w-md rounded-lg border border-stone-200 bg-white p-8">
      <h1 className="text-2xl font-semibold">Sign in</h1>
      <p className="mt-2 text-sm text-stone-600">
        Sign-in uses OpenID Connect with PKCE. Development uses the local issuer. Production sets OIDC_ISSUER to the company identity provider.
      </p>
      <a href="/api/auth/start" className="mt-6 inline-block rounded-md bg-stone-900 px-4 py-2 text-sm font-medium text-white">
        Continue
      </a>
    </section>
  );
}
