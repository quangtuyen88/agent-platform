const sessionIdPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function sandboxPreviewBase(sessionId: string, namespace = "sandboxes", port = 3000): string {
  if (!sessionIdPattern.test(sessionId) || !/^[a-z0-9-]+$/.test(namespace) || port < 1 || port > 65535) {
    throw Object.assign(new Error("preview target is not allowed"), { status: 400 });
  }
  return `http://sb-${sessionId}.${namespace}.svc.cluster.local:${port}`;
}

export async function proxyPreview(input: {
  baseUrl: string;
  path: string;
  fetchImpl?: typeof fetch;
}): Promise<{ status: number; body: string }> {
  if (!input.path.startsWith("/") || input.path.includes("..") || input.path.includes("://")) {
    throw Object.assign(new Error("preview path is not allowed"), { status: 400 });
  }
  const fetchImpl = input.fetchImpl ?? fetch;
  const response = await fetchImpl(`${input.baseUrl.replace(/\/$/, "")}${input.path}`);
  return { status: response.status, body: await response.text() };
}
