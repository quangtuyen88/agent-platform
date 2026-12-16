"use client";

import { FormEvent, useEffect, useState } from "react";

interface SessionRow {
  id: string;
  repo: string;
  task: string;
  state: string;
  prUrl: string | null;
  triggerSource: string;
}

export default function SessionsPage() {
  const [sessions, setSessions] = useState<SessionRow[]>([]);
  const [error, setError] = useState("");
  const [repo, setRepo] = useState("acme/app");
  const [task, setTask] = useState("");
  const [pending, setPending] = useState(false);
  const [infoClass, setInfoClass] = useState("internal");

  async function load() {
    const response = await fetch("/api/sessions");
    if (response.status === 401) {
      window.location.href = "/login";
      return;
    }
    const body = (await response.json()) as { sessions?: SessionRow[]; error?: string; guidance?: string };
    if (!response.ok) {
      setError(body.guidance || body.error || "Could not load sessions");
      return;
    }
    setSessions(body.sessions ?? []);
  }

  useEffect(() => {
    void load();
  }, []);

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    setPending(true);
    setError("");
    const response = await fetch("/api/sessions", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ repo, task, infoClass, triggerSource: "web" }),
    });
    const body = (await response.json()) as { id?: string; error?: string; guidance?: string };
    setPending(false);
    if (!response.ok) {
      setError(body.guidance || body.error || "Could not start the session");
      return;
    }
    if (body.id) window.location.href = `/sessions/${body.id}`;
  }

  return (
    <div className="grid gap-8 lg:grid-cols-[320px_1fr]">
      <form onSubmit={onSubmit} className="rounded-lg border border-stone-200 bg-white p-5">
        <h1 className="text-lg font-semibold">New session</h1>
        <label className="mt-4 block text-sm font-medium" htmlFor="repo">
          Repository
        </label>
        <input
          id="repo"
          value={repo}
          onChange={(event) => setRepo(event.target.value)}
          className="mt-1 w-full rounded-md border border-stone-300 px-3 py-2 text-sm"
          required
        />
        <label className="mt-4 block text-sm font-medium" htmlFor="class">
          Information class
        </label>
        <select id="class" value={infoClass} onChange={(event) => setInfoClass(event.target.value)} className="mt-1 w-full rounded-md border border-stone-300 px-3 py-2 text-sm">
          <option value="internal">internal</option>
          <option value="confidential">confidential</option>
        </select>
        <label className="mt-4 block text-sm font-medium" htmlFor="task">
          Task
        </label>
        <textarea
          id="task"
          value={task}
          onChange={(event) => setTask(event.target.value)}
          className="mt-1 h-28 w-full rounded-md border border-stone-300 px-3 py-2 text-sm"
          required
        />
        {error ? <p className="mt-3 text-sm text-red-700">{error}</p> : null}
        <button type="submit" disabled={pending} className="mt-4 rounded-md bg-stone-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-50">
          {pending ? "Starting" : "Start session"}
        </button>
      </form>
      <section>
        <h2 className="text-lg font-semibold">Sessions</h2>
        <ul className="mt-4 divide-y divide-stone-200 rounded-lg border border-stone-200 bg-white">
          {sessions.length === 0 ? <li className="px-4 py-6 text-sm text-stone-500">No sessions yet.</li> : null}
          {sessions.map((session) => (
            <li key={session.id} className="px-4 py-4">
              <a href={`/sessions/${session.id}`} className="font-medium hover:underline">
                {session.repo}
              </a>
              <p className="mt-1 text-sm text-stone-600">{session.task}</p>
              <p className="mt-2 text-xs uppercase tracking-wide text-stone-500">
                {session.state} · {session.triggerSource}
                {session.prUrl ? ` · ${session.prUrl}` : ""}
              </p>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
