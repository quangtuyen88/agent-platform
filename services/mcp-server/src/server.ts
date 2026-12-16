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

const port = Number(process.env.PORT || 8084);
if (process.argv[1]?.endsWith("server.ts")) {
  createServer(handle).listen(port, () => {
    process.stdout.write(`mcp listening on ${port}\n`);
  });
}
