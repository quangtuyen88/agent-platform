"use client";

import { FormEvent, useEffect, useState } from "react";
import { useParams } from "next/navigation";

interface SessionDetail {
  id: string;
  repo: string;
  task: string;
  state: string;
  prUrl: string | null;
  infoClassId: string;
}

interface SessionEvent {
  seq: number;
  kind: string;
  payload: Record<string, unknown>;
}

export default function SessionDetailPage() {
  const params = useParams<{ id: string }>();
  const id = params.id;
  const [session, setSession] = useState<SessionDetail | null>(null);
  const [events, setEvents] = useState<SessionEvent[]>([]);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    let stopped = false;
    async function load() {
      const response = await fetch(`/api/sessions/${id}`);
      if (response.status === 401) {
        window.location.href = "/login";
        return;
      }
      const body = (await response.json()) as SessionDetail;
      if (!stopped) setSession(body);
    }
    void load();
    const source = new EventSource(`/api/sessions/${id}/events`);
    source.onmessage = (event) => {
      const parsed = JSON.parse(event.data) as SessionEvent;
      setEvents((current) => (current.some((item) => item.seq === parsed.seq) ? current : [...current, parsed]));
      void load();
    };
    return () => {
      stopped = true;
      source.close();
    };
  }, [id]);

  async function send(event: FormEvent) {
    event.preventDefault();
    setError("");
    const response = await fetch(`/api/sessions/${id}/messages`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ message }),
    });
    if (!response.ok) {
      const body = (await response.json()) as { error?: string };
      setError(body.error || "Could not send");
      return;
    }
    setMessage("");
  }

  async function cancel() {
    await fetch(`/api/sessions/${id}/cancel`, { method: "POST" });
  }

  if (!session) return <p className="text-sm text-stone-500">Loading session…</p>;

  return (
    <section className="rounded-lg border border-stone-200 bg-white p-6">
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="text-xs uppercase tracking-wide text-stone-500">{session.infoClassId}</p>
          <h1 className="mt-1 text-2xl font-semibold">{session.repo}</h1>
          <p className="mt-2 text-stone-700">{session.task}</p>
        </div>
        <span className="rounded-full bg-stone-100 px-3 py-1 text-xs font-medium uppercase">{session.state}</span>
      </div>
      {session.prUrl ? (
        <a className="mt-4 inline-block text-sm font-medium underline" href={session.prUrl}>
          {session.prUrl}
        </a>
      ) : (
        <p className="mt-4 text-sm text-stone-500">Pull request link appears here when the agent opens one.</p>
      )}
      <div className="mt-6 flex gap-3">
        <button type="button" onClick={() => void cancel()} className="rounded-md border border-stone-300 px-3 py-2 text-sm">
          Cancel
        </button>
      </div>
      <form onSubmit={(event) => void send(event)} className="mt-6 flex gap-2">
        <input
          value={message}
          onChange={(event) => setMessage(event.target.value)}
          placeholder="Follow-up for the agent"
          className="flex-1 rounded-md border border-stone-300 px-3 py-2 text-sm"
        />
        <button className="rounded-md bg-stone-900 px-3 py-2 text-sm text-white" type="submit">
          Send
        </button>
      </form>
      {error ? <p className="mt-2 text-sm text-red-700">{error}</p> : null}
      <ol className="mt-6 space-y-2">
        {events.map((item) => (
          <li key={item.seq} className="rounded-md bg-stone-50 px-3 py-2 font-mono text-xs">
            {item.seq} {item.kind} {JSON.stringify(item.payload)}
          </li>
        ))}
      </ol>
    </section>
  );
}
