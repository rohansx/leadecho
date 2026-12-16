import { createFileRoute, redirect } from "@tanstack/react-router";
import { isDemandTab, type DemandTab } from "@/lib/demand";

// Demand lives under Insights now. Old links keep their ?tab= and the
// #theme-<id> the Overview links to, which opens that theme.
export const Route = createFileRoute("/_dashboard/demand")({
  validateSearch: (search: Record<string, unknown>): { tab?: DemandTab } => ({
    tab: isDemandTab(search.tab) ? search.tab : undefined,
  }),
  beforeLoad: ({ search, location }) => {
    throw redirect({ to: "/insights", search: { view: "demand", tab: search.tab }, hash: location.hash || undefined, replace: true });
  },
});
