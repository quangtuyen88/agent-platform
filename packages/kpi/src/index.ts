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

export function costPerMergedPr(usage: UsageRow[], mergedAgentPrs: number): number | null {
  if (mergedAgentPrs <= 0) return null;
  const tokens = usage.reduce((sum, row) => sum + row.inputTokens + row.outputTokens, 0);
  return tokens / mergedAgentPrs;
}
