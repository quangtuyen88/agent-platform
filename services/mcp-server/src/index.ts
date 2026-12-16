import { toolAllowed } from "@agent-platform/policy";

export interface ToolCall {
  name: string;
  infoClass: string;
}

export function listTools(infoClass: string): string[] {
  return ["github", "ci-readonly", "docs-mcp", "prod-logs-mcp", "data-platform-mcp"].filter((tool) => toolAllowed(infoClass, tool));
}

export function callTool(input: ToolCall): { ok: true; text: string } | { ok: false; reason: string } {
  if (!toolAllowed(input.infoClass, input.name)) {
    return { ok: false, reason: "tool_not_allowed_for_class" };
  }
  return { ok: true, text: `${input.name} is available to ${input.infoClass}` };
}
