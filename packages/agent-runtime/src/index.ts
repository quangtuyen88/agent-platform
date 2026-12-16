export interface AgentRunInput {
  sessionId: string;
  repo: string;
  task: string;
  egressBaseUrl: string;
  runtime: "claude" | "fake" | "codex" | "openhands";
  infoClass?: string;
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

function baseEnv(input: AgentRunInput, runtime: string): Record<string, string> {
  return {
    SESSION_ID: input.sessionId,
    REPO: input.repo,
    EGRESS_PROXY_URL: input.egressBaseUrl,
    ANTHROPIC_BASE_URL: `${input.egressBaseUrl}/llm/anthropic`,
    ANTHROPIC_API_KEY: placeholder,
    OPENAI_API_KEY: placeholder,
    AGENT_RUNTIME: runtime,
    INFO_CLASS: input.infoClass ?? "internal",
  };
}

/** Claude Code headless. The API key is a placeholder; the proxy swaps it. */
export function claudeCodeCommand(input: AgentRunInput): AgentCommand {
  return {
    command: ["claude", "-p", input.task, "--output-format", "json"],
    env: baseEnv(input, "claude-code"),
  };
}

export function codexCommand(input: AgentRunInput): AgentCommand {
  return {
    command: ["codex", "exec", "--skip-git-repo-check", input.task],
    env: { ...baseEnv(input, "codex"), OPENAI_BASE_URL: `${input.egressBaseUrl}/llm/openai` },
  };
}

export function openHandsCommand(input: AgentRunInput): AgentCommand {
  return {
    command: ["openhands", "--headless", "--task", input.task],
    env: baseEnv(input, "openhands"),
  };
}

export const adapters: Record<string, AgentAdapter> = {
  "claude-code": { name: "claude-code", command: claudeCodeCommand },
  codex: { name: "codex", command: codexCommand },
  openhands: { name: "openhands", command: openHandsCommand },
};

export function commandFor(runtime: string, input: AgentRunInput): AgentCommand {
  const adapter = adapters[runtime] ?? adapters["claude-code"];
  if (!adapter) throw new Error("no adapter");
  return adapter.command(input);
}

export const claudeCodeAdapter: AgentAdapter = adapters["claude-code"]!;
