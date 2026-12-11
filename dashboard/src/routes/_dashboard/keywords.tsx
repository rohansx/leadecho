import { createFileRoute, redirect } from "@tanstack/react-router";

// Keywords lives under Setup now; keep old links (and their #hash) working.
export const Route = createFileRoute("/_dashboard/keywords")({
  beforeLoad: ({ location }) => {
    throw redirect({ to: "/setup", search: { view: "keywords" }, hash: location.hash || undefined, replace: true });
  },
});
