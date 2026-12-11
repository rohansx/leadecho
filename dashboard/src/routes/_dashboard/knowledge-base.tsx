import { createFileRoute, redirect } from "@tanstack/react-router";

// The knowledge base lives under Setup now; keep old links (and their #hash) working.
export const Route = createFileRoute("/_dashboard/knowledge-base")({
  beforeLoad: ({ location }) => {
    throw redirect({ to: "/setup", search: { view: "knowledge" }, hash: location.hash || undefined, replace: true });
  },
});
