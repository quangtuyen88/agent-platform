"use client";

import { FormEvent, useEffect, useState } from "react";

interface Integration {
  id: string;
  provider: string;
  scope: "user" | "shared";
  secretRef: string;
}

export default function IntegrationsPage() {
  const [rows, setRows] = useState<Integration[]>([]);
  const [provider, setProvider] = useState("github");
  const [scope, setScope] = useState<"user" | "shared">("user");
  const [secretRef, setSecretRef] = useState("aws-secretsmanager:github/me");
  const [error, setError] = useState("");

  async function load() {
    const response = await fetch("/api/integrations");
    if (response.status === 401) {
      window.location.href = "/login";
      return;
    }
    const body = (await response.json()) as { integrations?: Integration[]; error?: string };
    setRows(body.integrations ?? []);
    setError(body.error ?? "");
  }

  useEffect(() => {
    void load();
  }, []);

  async function save(event: FormEvent) {
    event.preventDefault();
    setError("");
    const response = await fetch("/api/integrations", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ provider, scope, secretRef }),
    });
    const body = (await response.json()) as { error?: string };
    if (!response.ok) {
      setError(body.error || "Could not save");
      return;
    }
    await load();
  }

  async function remove(id: string) {
    await fetch(`/api/integrations/${id}`, { method: "DELETE" });
    await load();
  }

  return (
    <section className="space-y-6">
      <h1 className="text-2xl font-semibold">Integrations</h1>
      <form onSubmit={(event) => void save(event)} className="space-y-3 rounded-lg border border-stone-200 bg-white p-4">
        <input value={provider} onChange={(event) => setProvider(event.target.value)} className="w-full rounded-md border border-stone-300 px-3 py-2 text-sm" />
        <select value={scope} onChange={(event) => setScope(event.target.value === "shared" ? "shared" : "user")} className="w-full rounded-md border border-stone-300 px-3 py-2 text-sm">
          <option value="user">Personal</option>
          <option value="shared">Shared</option>
        </select>
        <input value={secretRef} onChange={(event) => setSecretRef(event.target.value)} className="w-full rounded-md border border-stone-300 px-3 py-2 text-sm" />
        <button className="rounded-md bg-stone-900 px-3 py-2 text-sm text-white" type="submit">Save secret ref</button>
        {error ? <p className="text-sm text-red-700">{error}</p> : null}
      </form>
      <ul className="space-y-2">
        {rows.map((row) => (
          <li key={row.id} className="flex items-center justify-between rounded-md border border-stone-200 bg-white px-3 py-2 text-sm">
            <span>{row.scope} {row.provider}: {row.secretRef}</span>
            <button type="button" onClick={() => void remove(row.id)} className="text-stone-600 underline">Delete</button>
          </li>
        ))}
      </ul>
    </section>
  );
}
