// The tab strip of a grouped page (Insights, Setup). Each tab is a link, so
// it can be opened in a new tab and the back button walks through them.
import { Link } from "@tanstack/react-router";
import { cn } from "@/lib/utils";

interface SectionTabsProps<K extends string> {
  label: string;
  to: "/insights" | "/setup";
  tabs: readonly { key: K; label: string }[];
  value: K;
}

export function SectionTabs<K extends string>({ label, to, tabs, value }: SectionTabsProps<K>) {
  return (
    <nav aria-label={label} className="flex gap-1 overflow-x-auto border-b border-border">
      {tabs.map((t) => (
        <Link
          key={t.key}
          to={to}
          // ponytail: cast, the search type differs per route; both take { view }.
          search={{ view: t.key } as never}
          aria-current={value === t.key ? "page" : undefined}
          className={cn(
            "-mb-px shrink-0 whitespace-nowrap rounded-t-md border-b-2 px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60",
            value === t.key ? "border-foreground font-medium text-foreground" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {t.label}
        </Link>
      ))}
    </nav>
  );
}
