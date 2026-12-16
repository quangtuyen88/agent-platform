export interface AgentRunInput {
  sessionId: string;
  repo: string;
  task: string;
  egressBaseUrl: string;
  runtime: "claude" | "fake";
}

export interface AgentCommand {
  command: string[];
  env: Record<string, string>;
}

export interface AgentAdapter {
  name: string;
  command(input: AgentRunInput): AgentCommand;
}

const placeholder = "placeholder";

/** Claude Code headless. The API key is a placeholder; the proxy swaps it. */
export function claudeCodeCommand(input: AgentRunInput): AgentCommand {
  return {
    command: ["claude", "-p", input.task, "--output-format", "json"],
    env: {
      SESSION_ID: input.sessionId,
      REPO: input.repo,
      EGRESS_PROXY_URL: input.egressBaseUrl,
      ANTHROPIC_BASE_URL: `${input.egressBaseUrl}/llm/anthropic`,
      ANTHROPIC_API_KEY: placeholder,
      AGENT_RUNTIME: input.runtime,
      INFO_CLASS: "internal",
    },
  };
}

export const claudeCodeAdapter: AgentAdapter = {
  name: "claude-code",
  command: claudeCodeCommand,
};

/** Phase 2 slots. They are not selected in Phase 1. */
export const futureAdapters = ["codex", "openhands"] as const;
