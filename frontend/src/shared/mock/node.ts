import { setupServer, type SetupServer } from "msw/node";

/**
 * Node transport for the mock world: the vite dev-server plugin boots one
 * process-level setupServer so every tab shares the same in-memory state.
 * Vitest keeps its own server; vite preview / e2e builds use browser.ts.
 */
const SERVER_KEY = Symbol.for("portcullis.mock.node-server");

interface GlobalWithMockServer {
  [SERVER_KEY]?: SetupServer;
}

/** Create-or-return the one node mock server for this process. */
export function ensureMockNodeServer(): SetupServer {
  const globalTarget = globalThis as typeof globalThis & GlobalWithMockServer;
  if (globalTarget[SERVER_KEY] === undefined) {
    const server = setupServer();
    server.listen({
      onUnhandledRequest(request, print) {
        const pathname = new URL(request.url).pathname;
        if (pathname.startsWith("/api/")) {
          print.error();
          throw new Error(`Unhandled API mock request: ${request.method} ${pathname}`);
        }
      },
    });
    globalTarget[SERVER_KEY] = server;
  }
  return globalTarget[SERVER_KEY];
}
