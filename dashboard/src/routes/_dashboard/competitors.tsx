import { createFileRoute, redirect } from "@tanstack/react-router";

// Competitors lives under Insights now; keep old links (and their #hash) working.
export const Route = createFileRoute("/_dashboard/competitors")({
  beforeLoad: ({ location }) => {
    throw redirect({ to: "/insights", search: { view: "competitors" }, hash: location.hash || undefined, replace: true });
  },
});
