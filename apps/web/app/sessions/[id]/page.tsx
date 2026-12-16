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

function Changes({
  id,
  body,
  onLoad,
}: {
  id: string;
  body: { files: { filename: string; patch: string }[]; ci: { state: string; statuses: { context: string; state: string }[] } } | null;
  onLoad: (body: { files: { filename: string; patch: string }[]; ci: { state: string; statuses: { context: string; state: string }[] } }) => void;
}) {
  useEffect(() => {
    void fetch(`/api/sessions/${id}/changes`).then(async (response) => {
      if (response.ok) onLoad((await response.json()) as { files: { filename: string; patch: string }[]; ci: { state: string; statuses: { context: string; state: string }[] } });
    });
  }, [id, onLoad]);
  if (!body) return <p className="mt-4 text-sm text-stone-500">Loading diff and CI.</p>;
  return (
    <div className="mt-4 space-y-3 text-sm">
      <p>CI {body.ci.state}</p>
      <ul>
        {body.ci.statuses.map((item) => (
          <li key={item.context}>{item.context}: {item.state}</li>
        ))}
      </ul>
      {body.files.length === 0 ? <p className="text-stone-500">No diff yet.</p> : null}
      {body.files.map((file) => (
        <pre key={file.filename} className="overflow-auto rounded-md bg-stone-950 p-3 text-xs text-stone-100">{file.filename}{"\n"}{file.patch}</pre>
      ))}
    </div>
  );
}

export default function SessionDetailPage() {
  const params = useParams<{ id: string }>();
  const id = params.id;
  const [session, setSession] = useState<SessionDetail | null>(null);
  const [events, setEvents] = useState<SessionEvent[]>([]);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [tab, setTab] = useState<"chat" | "changes" | "preview" | "terminal">("chat");
  const [command, setCommand] = useState("git status");
  const [terminal, setTerminal] = useState("");
  const [changes, setChanges] = useState<{ files: { filename: string; patch: string }[]; ci: { state: string; statuses: { context: string; state: string }[] } } | null>(null);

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

  async function takeover() {
    const response = await fetch(`/api/sessions/${id}/takeover`, { method: "POST" });
    if (!response.ok) {
      const body = (await response.json()) as { error?: string; guidance?: string };
      setError(body.guidance || body.error || "Could not take over");
      return;
    }
    window.location.reload();
  }

  async function runCommand(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`/api/sessions/${id}/terminal`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ command }),
    });
    const body = (await response.json()) as { output?: string; error?: string };
    setTerminal(body.output || body.error || "");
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
      <div className="mt-6 flex gap-2">
        {(["chat", "changes", "preview", "terminal"] as const).map((name) => (
          <button key={name} type="button" onClick={() => setTab(name)} className={`rounded-md px-3 py-1 text-sm ${tab === name ? "bg-stone-900 text-white" : "border border-stone-300"}`}>
            {name}
          </button>
        ))}
      </div>
      <div className="mt-6 flex gap-3">
        <button type="button" onClick={() => void cancel()} className="rounded-md border border-stone-300 px-3 py-2 text-sm">
          Cancel
        </button>
        <button type="button" onClick={() => void takeover()} className="rounded-md border border-stone-300 px-3 py-2 text-sm">
          Take over
        </button>
      </div>
      {tab === "changes" ? <Changes id={id} body={changes} onLoad={setChanges} /> : null}
      {tab === "preview" ? (
        <iframe title="preview" className="mt-4 h-64 w-full rounded-md border border-stone-200" src={`/api/sessions/${id}/preview?path=/`} />
      ) : null}
      {tab === "terminal" ? (
        <form onSubmit={(event) => void runCommand(event)} className="mt-4 space-y-2">
          <input value={command} onChange={(event) => setCommand(event.target.value)} className="w-full rounded-md border border-stone-300 px-3 py-2 font-mono text-sm" />
          <button className="rounded-md bg-stone-900 px-3 py-2 text-sm text-white" type="submit">Run</button>
          <pre className="rounded-md bg-stone-950 p-3 text-xs text-stone-100">{terminal}</pre>
        </form>
      ) : null}
      {tab === "chat" ? <form onSubmit={(event) => void send(event)} className="mt-6 flex gap-2">
        <input
          value={message}
          onChange={(event) => setMessage(event.target.value)}
          placeholder="Follow-up for the agent"
          className="flex-1 rounded-md border border-stone-300 px-3 py-2 text-sm"
        />
        <button className="rounded-md bg-stone-900 px-3 py-2 text-sm text-white" type="submit">
          Send
        </button>
      </form> : null}
      {error ? <p className="mt-2 text-sm text-red-700">{error}</p> : null}
      {tab === "chat" ? <ol className="mt-6 space-y-2">
        {events.map((item) => (
          <li key={item.seq} className="rounded-md bg-stone-50 px-3 py-2 font-mono text-xs">
            {item.seq} {item.kind} {JSON.stringify(item.payload)}
          </li>
        ))}
      </ol> : null}
    </section>
  );
}
