import { RouterProvider } from "react-router";
import { appRouter } from "@/app/router/router";

/** Router host: the normal application tree. */
export function AppRouter() {
  return <RouterProvider router={appRouter} useTransitions={false} />;
}
