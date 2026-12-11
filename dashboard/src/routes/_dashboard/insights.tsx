// Insights: what the market asks for, what competitors do, and whether
// LeadEcho pays off, one tab each (?view=). Demand keeps its own ?tab=.
import { createFileRoute } from "@tanstack/react-router";
import { isDemandTab, type DemandTab } from "@/lib/demand";
import { INSIGHTS_TABS, pickView, type InsightsView } from "@/lib/sections";
import { SectionTabs } from "@/components/layout/section-tabs";
import { DemandPage } from "@/components/insights/demand-page";
import { CompetitorsPage } from "@/components/insights/competitors-page";
import { AnalyticsPage } from "@/components/insights/analytics-page";

export const Route = createFileRoute("/_dashboard/insights")({
  validateSearch: (search: Record<string, unknown>): { view?: InsightsView; tab?: DemandTab } => ({
    view: pickView(INSIGHTS_TABS, search.view),
    tab: isDemandTab(search.tab) ? search.tab : undefined,
  }),
  component: InsightsPage,
});

function InsightsPage() {
  const { view = "demand" } = Route.useSearch();
  return (
    <div className="mx-auto max-w-5xl space-y-5">
      <h1 className="sr-only">Insights</h1>
      <SectionTabs label="Insights" to="/insights" tabs={INSIGHTS_TABS} value={view} />
      {view === "demand" && <DemandPage />}
      {view === "competitors" && <CompetitorsPage />}
      {view === "analytics" && <AnalyticsPage />}
    </div>
  );
}
