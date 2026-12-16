import { spawn } from "node:child_process";

const sessionIdPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function kubectlExecArgs(sessionId: string, namespace: string, command: string): string[] {
  if (!sessionIdPattern.test(sessionId) || !/^[a-z0-9-]+$/.test(namespace)) {
    throw Object.assign(new Error("terminal target is not allowed"), { status: 400 });
  }
  return ["kubectl", "exec", "-n", namespace, `sb-${sessionId}`, "-c", "agent", "--", "sh", "-c", command];
}

export function runArgv(argv: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    const child = spawn(/* turbopackIgnore: true */ argv[0] ?? "", argv.slice(1), { shell: false });
    const chunks: Buffer[] = [];
    const errors: Buffer[] = [];
    child.stdout.on("data", (chunk: Buffer) => chunks.push(chunk));
    child.stderr.on("data", (chunk: Buffer) => errors.push(chunk));
    child.on("error", reject);
    child.on("close", (code) => {
      if (code !== 0) {
        reject(new Error(Buffer.concat(errors).toString() || `exit ${code}`));
        return;
      }
      resolve(Buffer.concat(chunks).toString());
    });
  });
}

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
