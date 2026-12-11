// Setup: what LeadEcho listens for, the problems your product solves, and
// what it knows about your product, one tab each (?view=).
import { createFileRoute } from "@tanstack/react-router";
import { SETUP_TABS, pickView, type SetupView } from "@/lib/sections";
import { SectionTabs } from "@/components/layout/section-tabs";
import { KeywordsPage } from "@/components/setup/keywords-page";
import { ProfilesPage } from "@/components/setup/profiles-page";
import { KnowledgeBasePage } from "@/components/setup/knowledge-base-page";

export const Route = createFileRoute("/_dashboard/setup")({
  validateSearch: (search: Record<string, unknown>): { view?: SetupView } => ({
    view: pickView(SETUP_TABS, search.view),
  }),
  component: SetupPage,
});

function SetupPage() {
  const { view = "keywords" } = Route.useSearch();
  return (
    <div className="mx-auto max-w-5xl space-y-5">
      <h1 className="sr-only">Setup</h1>
      <SectionTabs label="Setup" to="/setup" tabs={SETUP_TABS} value={view} />
      {view === "keywords" && <KeywordsPage />}
      {view === "profiles" && <ProfilesPage />}
      {view === "knowledge" && <KnowledgeBasePage />}
    </div>
  );
}
