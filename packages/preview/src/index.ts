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
