export interface KpiSession {
  triggerSource: "slack" | "web" | "schedule" | "event";
  principalKind: "person" | "service_account";
  createdAt: string;
  userId: string;
  engineer: boolean;
}

export interface KpiPullRequest {
  authorKind: "agent" | "human" | "bot";
  createdAt: string;
  mergedAt: string | null;
}

export interface UsageRow {
  inputTokens: number;
  outputTokens: number;
  route: string;
}

export interface SessionKpi {
  human: number;
  automatic: number;
  users: number;
  engineers: number;
}

export function sessionKpi(rows: KpiSession[], now: Date): SessionKpi {
  const start = now.getTime() - 30 * 24 * 60 * 60 * 1000;
  const recent = rows.filter((row) => Date.parse(row.createdAt) >= start);
  const users = new Set(recent.map((row) => row.userId));
  const engineers = new Set(recent.filter((row) => row.engineer).map((row) => row.userId));
  return {
    human: recent.filter((row) => row.triggerSource === "slack" || row.triggerSource === "web").length,
    automatic: recent.filter((row) => row.triggerSource === "schedule" || row.triggerSource === "event").length,
    users: users.size,
    engineers: engineers.size,
  };
}

export interface PrKpi {
  agentShare: number;
  mergedAgentShare: number;
  agentCreated: number;
  agentMerged: number;
  createdDelta: number;
  mergedDelta: number;
}

function inWeek(iso: string, start: number, end: number): boolean {
  const at = Date.parse(iso);
  return at >= start && at < end;
}

export function prKpi(rows: KpiPullRequest[], now: Date): PrKpi {
  const week = 7 * 24 * 60 * 60 * 1000;
  const thisStart = now.getTime() - week;
  const prevStart = thisStart - week;
  const created = rows.filter((row) => inWeek(row.createdAt, thisStart, now.getTime()));
  const previous = rows.filter((row) => inWeek(row.createdAt, prevStart, thisStart));
  const agent = created.filter((row) => row.authorKind === "agent");
  const merged = created.filter((row) => row.mergedAt && inWeek(row.mergedAt, thisStart, now.getTime()));
  const agentMerged = merged.filter((row) => row.authorKind === "agent");
  const prevAgent = previous.filter((row) => row.authorKind === "agent");
  const prevMerged = previous.filter((row) => row.authorKind === "agent" && row.mergedAt && inWeek(row.mergedAt, prevStart, thisStart));
  return {
    agentShare: created.length === 0 ? 0 : agent.length / created.length,
    mergedAgentShare: merged.length === 0 ? 0 : agentMerged.length / merged.length,
    agentCreated: agent.length,
    agentMerged: agentMerged.length,
    createdDelta: agent.length - prevAgent.length,
    mergedDelta: agentMerged.length - prevMerged.length,
  };
}

export function prsByDay(rows: KpiPullRequest[]): Record<string, { agent: number; human: number; bot: number }> {
  const out: Record<string, { agent: number; human: number; bot: number }> = {};
  for (const row of rows) {
    const day = row.createdAt.slice(0, 10);
    const bucket = out[day] ?? { agent: 0, human: 0, bot: 0 };
    bucket[row.authorKind] += 1;
    out[day] = bucket;
  }
  return out;
}

export interface WeeklyReport {
  weekStart: string;
  humanSessions: number;
  automaticSessions: number;
  pullRequests: number;
  merged: number;
  tokens: number;
}

export function weeklyUsage(input: { sessions: KpiSession[]; pullRequests: KpiPullRequest[]; tokens: number; now: Date }): WeeklyReport {
  const start = input.now.getTime() - 7 * 24 * 60 * 60 * 1000;
  const sessions = input.sessions.filter((row) => Date.parse(row.createdAt) >= start);
  const pullRequests = input.pullRequests.filter((row) => Date.parse(row.createdAt) >= start);
  return {
    weekStart: new Date(start).toISOString(),
    humanSessions: sessions.filter((row) => row.triggerSource === "slack" || row.triggerSource === "web").length,
    automaticSessions: sessions.filter((row) => row.triggerSource === "schedule" || row.triggerSource === "event").length,
    pullRequests: pullRequests.length,
    merged: pullRequests.filter((row) => row.mergedAt && Date.parse(row.mergedAt) >= start).length,
    tokens: input.tokens,
  };
}

export function parsePrometheusScalar(body: unknown): number | null {
  const value = (body as { data?: { result?: { value?: [number, string] }[] } }).data?.result?.[0]?.value?.[1];
  if (value === undefined) return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
}

export async function queryPrometheus(base: string, query: string, fetchImpl: typeof fetch = fetch): Promise<number | null> {
  const response = await fetchImpl(`${base.replace(/\/$/, "")}/api/v1/query?query=${encodeURIComponent(query)}`);
  if (!response.ok) return null;
  return parsePrometheusScalar(await response.json());
}

export function costPerMergedPr(usage: UsageRow[], mergedAgentPrs: number): number | null {
  if (mergedAgentPrs <= 0) return null;
  const tokens = usage.reduce((sum, row) => sum + row.inputTokens + row.outputTokens, 0);
  return tokens / mergedAgentPrs;
}
