/**
 * The one local server the harness serves both Hubs from:
 *
 *   /            the current Hub's frontend, files unmodified,
 *   /wails/runtime.js  the shim (`shim/wails-runtime.ts`) where Wails would
 *                serve its runtime module,
 *   /next/       the new Hub's parity host page.
 */
import { createServer } from "node:http";
import { readFile, stat } from "node:fs/promises";
import { extname, join, normalize, resolve, sep } from "node:path";

export interface StaticFiles {
  legacyRoot: string;
  nextRoot: string;
  shimFile: string;
}

export interface Server {
  origin: string;
  close(): Promise<void>;
}

const MIME: Record<string, string> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".woff2": "font/woff2",
};

function safeJoin(root: string, urlPath: string): string | null {
  const target = normalize(join(root, urlPath));
  return target === root || target.startsWith(root + sep) ? target : null;
}

export async function startServer(files: StaticFiles): Promise<Server> {
  const legacyRoot = resolve(files.legacyRoot);
  const nextRoot = resolve(files.nextRoot);

  const server = createServer((req, res) => {
    void (async () => {
      const url = new URL(req.url ?? "/", "http://localhost");
      let filePath: string | null;
      if (url.pathname === "/wails/runtime.js") {
        filePath = resolve(files.shimFile);
      } else if (url.pathname === "/next") {
        filePath = join(nextRoot, "index.html");
      } else if (url.pathname.startsWith("/next/")) {
        filePath = safeJoin(nextRoot, url.pathname.slice("/next".length));
      } else {
        filePath = safeJoin(legacyRoot, url.pathname);
      }
      if (!filePath) {
        res.writeHead(403).end("forbidden");
        return;
      }
      if (url.pathname.endsWith("/")) filePath = join(filePath, "index.html");
      try {
        const info = await stat(filePath);
        if (info.isDirectory()) filePath = join(filePath, "index.html");
        const body = await readFile(filePath);
        res.writeHead(200, {
          "content-type": MIME[extname(filePath)] ?? "application/octet-stream",
          "cache-control": "no-store",
        });
        res.end(body);
      } catch {
        res.writeHead(404).end("not found");
      }
    })();
  });

  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const address = server.address();
  if (address === null || typeof address === "string") throw new Error("parity: no server port");
  return {
    origin: `http://127.0.0.1:${address.port}`,
    close: () => new Promise<void>((done) => server.close(() => done())),
  };
}
