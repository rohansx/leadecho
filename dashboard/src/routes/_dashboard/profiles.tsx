import { createFileRoute, redirect } from "@tanstack/react-router";

// Profiles lives under Setup now; keep old links (and their #hash) working.
export const Route = createFileRoute("/_dashboard/profiles")({
  beforeLoad: ({ location }) => {
    throw redirect({ to: "/setup", search: { view: "profiles" }, hash: location.hash || undefined, replace: true });
  },
});
