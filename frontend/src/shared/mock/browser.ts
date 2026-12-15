import { setupWorker } from "msw/browser";
import { v1Handlers } from "@/shared/mock/scenarios";

/**
 * Browser MSW worker for mock-driven development and e2e (VITE_ENABLE_MOCK).
 * It serves the /api/v1 surface only: the v4 mock world was retired.
 */
export async function startMockWorker(): Promise<void> {
  const worker = setupWorker(...v1Handlers());
  await worker.start({
    onUnhandledRequest(request, print) {
      const pathname = new URL(request.url).pathname;
      if (pathname.startsWith("/api/")) {
        print.error();
        throw new Error(`Unhandled API mock request: ${request.method} ${pathname}`);
      }
    },
    quiet: import.meta.env.VITE_DEMO_MODE === "true",
  });
}
