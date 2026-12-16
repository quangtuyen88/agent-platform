"use client";

import { FormEvent, useEffect, useState } from "react";

const starter = `name: notes
agent: claude-code
principal: sa:notes
env_profile: light
info_class: internal
trigger:
  kind: schedule
  cron: "0 9 * * 1"
`;

interface Draft {
  id: string;
  name: string;
  document: string;
}

export default function UseCasesPage() {
  const [document, setDocument] = useState(starter);
  const [rows, setRows] = useState<Draft[]>([]);
  const [error, setError] = useState("");

  async function load() {
    const response = await fetch("/api/usecases");
    if (response.status === 401) {
      window.location.href = "/login";
      return;
    }
    const body = (await response.json()) as { useCases?: Draft[]; error?: string };
    setRows(body.useCases ?? []);
  }

  useEffect(() => {
    void load();
  }, []);

  async function save(event: FormEvent) {
    event.preventDefault();
    setError("");
    const response = await fetch("/api/usecases", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ document }),
    });
    const body = (await response.json()) as { error?: string };
    if (!response.ok) {
      setError(body.error || "Could not save");
      return;
    }
    await load();
  }

  return (
    <section className="space-y-6">
      <h1 className="text-2xl font-semibold">Use cases</h1>
      <form onSubmit={(event) => void save(event)} className="space-y-3">
        <textarea value={document} onChange={(event) => setDocument(event.target.value)} rows={12} className="w-full rounded-md border border-stone-300 px-3 py-2 font-mono text-sm" />
        <button className="rounded-md bg-stone-900 px-3 py-2 text-sm text-white" type="submit">Save use case</button>
        {error ? <p className="text-sm text-red-700">{error}</p> : null}
      </form>
      <ul className="space-y-2 text-sm">
        {rows.map((row) => (
          <li key={row.id} className="rounded-md border border-stone-200 bg-white px-3 py-2">{row.name}</li>
        ))}
      </ul>
    </section>
  );
}
