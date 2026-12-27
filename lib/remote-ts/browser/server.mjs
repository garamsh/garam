// Serves page.ts, bundled, to a browser on this machine.
import { createServer } from "node:http";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

// The server answers html at every path but the script's. A loopback
// address is a secure context, which WebCrypto asks for.
export async function serve(html, port) {
  const { outputFiles } = await build({
    entryPoints: [fileURLToPath(new URL("page.ts", import.meta.url))],
    bundle: true,
    write: false,
    format: "iife",
  });
  const script = outputFiles[0].contents;
  const server = createServer((request, response) => {
    const js = request.url === "/page.js";
    response.setHeader(
      "content-type",
      js ? "text/javascript" : "text/html; charset=utf-8",
    );
    response.end(js ? script : html);
  });
  await new Promise((done, failed) => {
    server.once("error", failed);
    server.listen(port, "127.0.0.1", done);
  });
  return server;
}
