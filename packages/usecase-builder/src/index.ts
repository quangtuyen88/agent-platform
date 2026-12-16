export interface UseCaseDocument {
  name: string;
  agent: string;
  principal: string;
  envProfile: string;
  infoClass: string;
  triggerKind: string;
  filter: string;
  cron: string;
}

const secretPattern = /ghu_|ghp_|github_pat_|sk-ant-|BEGIN |AKIA/;

export function validateUseCase(document: string): UseCaseDocument {
  if (secretPattern.test(document)) throw new Error("use case contains a secret value");
  const fields = parseFields(document);
  const parsed: UseCaseDocument = {
    name: fields.name ?? "",
    agent: fields.agent ?? "",
    principal: fields.principal ?? "",
    envProfile: fields.env_profile ?? "",
    infoClass: fields.info_class ?? "",
    triggerKind: fields.kind ?? "",
    filter: fields.filter ?? "",
    cron: fields.cron ?? "",
  };
  for (const key of ["name", "agent", "principal", "envProfile", "infoClass"] as const) {
    if (!parsed[key].trim()) throw new Error(`${key} is required`);
  }
  if (parsed.triggerKind === "event" && !parsed.filter.trim()) throw new Error("event trigger needs a CEL filter");
  if (parsed.triggerKind === "schedule" && !cronOk(parsed.cron)) throw new Error("schedule needs a 5-field cron");
  return parsed;
}

function parseFields(document: string): Record<string, string> {
  const out: Record<string, string> = {};
  let block: string | null = null;
  let blockText: string[] = [];
  const flush = () => {
    if (!block) return;
    out[block] = blockText.join(" ").trim();
    block = null;
    blockText = [];
  };
  for (const line of document.split(/\r?\n/)) {
    if (block && (line.startsWith(" ") || line.startsWith("\t") || line.trim() === "")) {
      blockText.push(line.trim());
      continue;
    }
    flush();
    const match = /^\s*([A-Za-z0-9_]+):\s*(.*)$/.exec(line);
    if (!match) continue;
    const key = match[1] ?? "";
    const value = (match[2] ?? "").trim();
    if (value === ">" || value === "|") {
      block = key;
      continue;
    }
    out[key] = value.replace(/^["']|["']$/g, "");
  }
  flush();
  return out;
}

function cronOk(value: string): boolean {
  const fields = value.trim().split(/\s+/);
  if (fields.length !== 5) return false;
  return fields.every((field) => /^(\*|\d+)(,(\*|\d+))*$/.test(field) || /^\d+-\d+$/.test(field) || /^\*\/\d+$/.test(field));
}
