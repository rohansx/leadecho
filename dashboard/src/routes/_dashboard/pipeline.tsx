import { createFileRoute, redirect } from "@tanstack/react-router";

// The pipeline board is gone: leads you replied to are a queue in Leads now.
export const Route = createFileRoute("/_dashboard/pipeline")({
  beforeLoad: () => {
    throw redirect({ to: "/inbox", search: { queue: "replied" }, replace: true });
  },
});
