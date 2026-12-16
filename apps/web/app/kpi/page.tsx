"use client";

import { useEffect, useState } from "react";

interface KpiBody {
  sessions?: { human: number; automatic: number; users: number; engineers: number };
  pullRequests?: { agentShare: number; agentCreated: number; agentMerged: number; createdDelta: number; mergedDelta: number };
  byDay?: Record<string, { agent: number; human: number; bot: number }>;
  error?: string;
}

export default function KpiPage() {
  const [body, setBody] = useState<KpiBody>({});
  useEffect(() => {
    void fetch("/api/kpi").then(async (response) => {
      if (response.status === 401) window.location.href = "/login";
      setBody((await response.json()) as KpiBody);
    });
  }, []);
  const days = Object.entries(body.byDay ?? {});
  return (
    <section className="space-y-6">
      <h1 className="text-2xl font-semibold">Usage and pull requests</h1>
      {body.error ? <p className="text-sm text-red-700">{body.error}</p> : null}
      <div className="grid gap-4 sm:grid-cols-4">
        <Stat label="Human sessions, 30 days" value={body.sessions?.human} />
        <Stat label="Automatic sessions, 30 days" value={body.sessions?.automatic} />
        <Stat label="Users" value={body.sessions?.users} />
        <Stat label="Engineers" value={body.sessions?.engineers} />
      </div>
      <div className="grid gap-4 sm:grid-cols-3">
        <Stat label="Agent PRs this week" value={body.pullRequests?.agentCreated} />
        <Stat label="Agent PRs merged" value={body.pullRequests?.agentMerged} />
        <Stat label="Created vs last week" value={body.pullRequests?.createdDelta} />
      </div>
      <ul className="space-y-2 text-sm">
        {days.map(([day, counts]) => (
          <li key={day} className="rounded-md border border-stone-200 bg-white px-3 py-2">
            {day}: agent {counts.agent}, human {counts.human}, bot {counts.bot}
          </li>
        ))}
      </ul>
    </section>
  );
}

function Stat({ label, value }: { label: string; value: number | undefined }) {
  return (
    <div className="rounded-lg border border-stone-200 bg-white p-4">
      <p className="text-xs uppercase tracking-wide text-stone-500">{label}</p>
      <p className="mt-2 text-2xl font-semibold">{value ?? "–"}</p>
    </div>
  );
}
