import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { callTool, listTools } from "./index.ts";

export function handle(req: IncomingMessage, res: ServerResponse): void {
  const url = new URL(req.url ?? "/", "http://mcp.local");
  if (url.pathname === "/healthz") {
    res.writeHead(200, { "content-type": "text/plain" });
    res.end("ok");
    return;
  }
  const infoClass = url.searchParams.get("info_class") ?? "internal";
  if (url.pathname === "/tools" && req.method === "GET") {
    res.writeHead(200, { "content-type": "application/json" });
    res.end(JSON.stringify({ tools: listTools(infoClass) }));
    return;
  }
  if (url.pathname === "/mcp" && req.method === "POST") {
    readJson(req, res, (body) => {
      const rpc = body as { id?: string | number | null; method?: string; params?: { name?: string; info_class?: string } };
      const infoClass = rpc.params?.info_class ?? infoClassFrom(url);
      if (rpc.method === "initialize") {
        writeRpc(res, rpc.id, { protocolVersion: "2024-11-05", capabilities: { tools: {} }, serverInfo: { name: "agent-platform", version: "0.1.0" } });
        return;
      }
      if (rpc.method === "ping") {
        writeRpc(res, rpc.id, {});
        return;
      }
      if (rpc.method === "tools/list") {
        writeRpc(res, rpc.id, { tools: listTools(infoClass).map((name) => ({ name, inputSchema: { type: "object" } })) });
        return;
      }
      if (rpc.method === "tools/call") {
        const result = callTool({ name: rpc.params?.name ?? "", infoClass });
        if (!result.ok) {
          writeRpc(res, rpc.id, undefined, { code: -32001, message: result.reason }, 403);
          return;
        }
        writeRpc(res, rpc.id, { content: [{ type: "text", text: result.text }] });
        return;
      }
      writeRpc(res, rpc.id, undefined, { code: -32601, message: "method not found" });
    });
    return;
  }
  if (url.pathname === "/tools/call" && req.method === "POST") {
    const chunks: Buffer[] = [];
    req.on("data", (chunk) => chunks.push(chunk));
    req.on("end", () => {
      let name = "";
      try {
        const body = JSON.parse(Buffer.concat(chunks).toString() || "{}") as { name?: string };
        name = body.name ?? "";
      } catch {
        res.writeHead(400);
        res.end();
        return;
      }
      const result = callTool({ name, infoClass });
      res.writeHead(result.ok ? 200 : 403, { "content-type": "application/json" });
      res.end(JSON.stringify(result));
    });
    return;
  }
  res.writeHead(404);
  res.end();
}

function infoClassFrom(url: URL): string {
  return url.searchParams.get("info_class") ?? "internal";
}

function readJson(req: IncomingMessage, res: ServerResponse, done: (body: unknown) => void): void {
  const chunks: Buffer[] = [];
  req.on("data", (chunk) => chunks.push(chunk));
  req.on("end", () => {
    try {
      done(JSON.parse(Buffer.concat(chunks).toString() || "{}"));
    } catch {
      res.writeHead(400);
      res.end();
    }
  });
}

function writeRpc(
  res: ServerResponse,
  id: string | number | null | undefined,
  result?: unknown,
  error?: { code: number; message: string },
  status = 200,
): void {
  const body = error ? { jsonrpc: "2.0", id: id ?? null, error } : { jsonrpc: "2.0", id: id ?? null, result };
  res.writeHead(status, { "content-type": "application/json" });
  res.end(JSON.stringify(body));
}

const port = Number(process.env.PORT || 8084);
if (process.argv[1]?.endsWith("server.ts")) {
  createServer(handle).listen(port, () => {
    process.stdout.write(`mcp listening on ${port}\n`);
  });
}
