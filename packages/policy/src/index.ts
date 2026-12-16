export interface ClassRecord {
  rank: number;
  enabled: boolean;
  tools: string[];
  viewers: string;
  modelRoute: "external-approved" | "local";
  allowedModels: string[];
}

export const classCatalog: Record<string, ClassRecord> = {
  internal: {
    rank: 10,
    enabled: true,
    tools: ["github", "ci-readonly", "docs-mcp"],
    viewers: "group:all-employees",
    modelRoute: "external-approved",
    allowedModels: ["claude-sonnet", "claude-haiku"],
  },
  confidential: {
    rank: 20,
    enabled: true,
    tools: ["github", "ci-readonly", "docs-mcp", "prod-logs-mcp", "data-platform-mcp"],
    viewers: "group:confidential-cleared",
    modelRoute: "local",
    allowedModels: ["vllm", "sglang"],
  },
};

export interface ClassGuidance {
  allow: boolean;
  reason: string;
  guidance: string;
}

/** Known platform classes. Enabled is still required before a session starts. */
export function phase1Allows(infoClass: string | undefined): boolean {
  const id = (infoClass ?? "").trim().toLowerCase();
  return id === "internal" || id === "confidential";
}

export function classGuidance(infoClass: string | undefined): string {
  const id = (infoClass ?? "").trim().toLowerCase();
  if (id === "confidential") {
    return "Class confidential fails closed until it is enabled, and even then it cannot call an external model API.";
  }
  if (id === "internal") return "Class internal uses the approved external model route.";
  return "Unknown information class. The platform fails closed.";
}

export function decideClass(infoClass: string | undefined): ClassGuidance {
  const id = (infoClass ?? "").trim().toLowerCase();
  const record = classCatalog[id];
  if (!record || !record.enabled) {
    return { allow: false, reason: "class_disabled", guidance: classGuidance(infoClass) };
  }
  return { allow: true, reason: "class_enabled", guidance: "" };
}

export function rankOf(infoClass: string | undefined): number {
  return classCatalog[(infoClass ?? "").trim().toLowerCase()]?.rank ?? 0;
}

export function canRaise(from: string, to: string): ClassGuidance {
  const current = classCatalog[from.trim().toLowerCase()];
  const target = classCatalog[to.trim().toLowerCase()];
  if (!current || !target || !target.enabled) {
    return { allow: false, reason: "class_disabled", guidance: classGuidance(to) };
  }
  if (target.rank <= current.rank) {
    return { allow: false, reason: "no_downgrade", guidance: "A session class can be raised, not lowered." };
  }
  return { allow: true, reason: "rank_increase", guidance: "" };
}

export interface ViewerPrincipal {
  maxClass: string;
  groups?: string[];
}

export function canViewSession(sessionClass: string, principal: ViewerPrincipal): boolean {
  const record = classCatalog[sessionClass];
  if (!record) return false;
  if (sessionClass === "internal") return true;
  return principal.maxClass === "confidential" || (principal.groups ?? []).includes(record.viewers);
}

export function toolAllowed(sessionClass: string, tool: string): boolean {
  const record = classCatalog[sessionClass];
  return Boolean(record?.enabled && record.tools.includes(tool));
}

export interface ModelRoute {
  allow: boolean;
  route: string;
  reason: string;
}

const externalModels = (model: string) => model.startsWith("claude") || model.startsWith("gpt");

export function routeModel(infoClass: string, model: string): ModelRoute {
  const record = classCatalog[infoClass];
  if (!record?.enabled) return { allow: false, route: "", reason: "class_disabled" };
  if (record.modelRoute === "local") {
    if (externalModels(model) || !record.allowedModels.includes(model)) {
      return { allow: false, route: "", reason: "external_model_blocked" };
    }
    return { allow: true, route: "local", reason: "local_route" };
  }
  if (!record.allowedModels.includes(model) || model === "vllm" || model === "sglang") {
    return { allow: false, route: "", reason: "model_not_allowed" };
  }
  return { allow: true, route: "external-approved", reason: "external_approved" };
}

/** Structured review. The agent reason is not a parameter and cannot change the result. */
export function riskStatus(kind: string, host: string, port: number): "pending" | "invalid" {
  if (kind !== "egress" && kind !== "class_raise") return "invalid";
  if (kind === "egress" && (host.trim() === "" || port <= 0)) return "invalid";
  return "pending";
}

export function assertSecretRef(secretRef: string): void {
  if (/ghu_|ghp_|github_pat_|sk-ant-|BEGIN |AKIA/.test(secretRef)) {
    throw new Error("integrations store a secret_ref, not a secret value");
  }
}
