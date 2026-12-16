export interface ChangeFile {
  filename: string;
  status: string;
  patch: string;
}

export interface ChangeStatus {
  context: string;
  state: string;
}

export interface Changes {
  prUrl: string | null;
  files: ChangeFile[];
  ci: { state: string; statuses: ChangeStatus[] };
}

export function parsePullRequest(prUrl: string | null): { repo: string; number: number } | null {
  if (!prUrl) return null;
  const match = /^https:\/\/github\.com\/([A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+)\/pull\/(\d+)\/?$/.exec(prUrl);
  if (!match?.[1] || !match[2]) return null;
  return { repo: match[1], number: Number(match[2]) };
}

export async function loadChanges(input: {
  prUrl: string | null;
  apiBase?: string;
  fetchImpl?: typeof fetch;
}): Promise<Changes> {
  const parsed = parsePullRequest(input.prUrl);
  if (!parsed) return { prUrl: input.prUrl, files: [], ci: { state: "unknown", statuses: [] } };
  const fetchImpl = input.fetchImpl ?? fetch;
  const api = (input.apiBase ?? "https://api.github.com").replace(/\/$/, "");
  const pull = (await (await fetchImpl(`${api}/repos/${parsed.repo}/pulls/${parsed.number}`)).json()) as { head?: { sha?: string } };
  const files = (await (await fetchImpl(`${api}/repos/${parsed.repo}/pulls/${parsed.number}/files`)).json()) as { filename?: string; status?: string; patch?: string }[];
  const sha = pull.head?.sha ?? "";
  const status = sha
    ? ((await (await fetchImpl(`${api}/repos/${parsed.repo}/commits/${sha}/status`)).json()) as { state?: string; statuses?: { context?: string; state?: string }[] })
    : { state: "unknown", statuses: [] };
  return {
    prUrl: input.prUrl,
    files: Array.isArray(files) ? files.map((file) => ({ filename: file.filename ?? "", status: file.status ?? "", patch: file.patch ?? "" })) : [],
    ci: {
      state: status.state ?? "unknown",
      statuses: (status.statuses ?? []).map((item) => ({ context: item.context ?? "", state: item.state ?? "" })),
    },
  };
}
