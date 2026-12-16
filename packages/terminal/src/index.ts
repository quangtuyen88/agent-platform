export interface TerminalResult {
  output: string;
  audited: boolean;
}

const blocked = /ghu_|ghp_|sk-ant-|BEGIN |rm\s+-rf\s+\/|curl\s+[^\n]*\|\s*(sh|bash)/i;

export async function runTerminalCommand(input: {
  sessionId: string;
  command: string;
  infoClass: string;
  canView: boolean;
  exec: (sessionId: string, command: string) => Promise<string>;
  audit: (action: string, detail: Record<string, unknown>) => Promise<void>;
}): Promise<TerminalResult> {
  if (!input.canView) throw Object.assign(new Error("not allowed to view this session"), { status: 403 });
  const command = input.command.trim();
  if (!command || command.length > 2000) throw Object.assign(new Error("command length must be 1..2000"), { status: 400 });
  if (blocked.test(command)) throw Object.assign(new Error("command looks unsafe"), { status: 400 });
  await input.audit("terminal.exec", { session_id: input.sessionId, info_class: input.infoClass, command });
  const output = await input.exec(input.sessionId, command);
  return { output, audited: true };
}
