import { createFileRoute, redirect } from "@tanstack/react-router";

// Analytics lives under Insights now; keep old links (and their #hash) working.
export const Route = createFileRoute("/_dashboard/analytics")({
  beforeLoad: ({ location }) => {
    throw redirect({ to: "/insights", search: { view: "analytics" }, hash: location.hash || undefined, replace: true });
  },
});
