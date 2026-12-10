// Person360: who wrote this lead, what they need, and how to reach them.
import { useQuery } from "@tanstack/react-query";
import { ExternalLink, Link2, MapPin, Building2, Users } from "lucide-react";
import { Button } from "@/components/ui/button";
import { getMentionPerson360 } from "@/lib/api";
import { QUERY_KEYS } from "@/lib/constants";
import { confidenceBand, icpFitBand, platformTone } from "@/lib/tones";
import { initialOf, pct } from "@/lib/person360";
import { cn } from "@/lib/utils";
import type { Person360Person, PersonIdentity } from "@/lib/types";
import { DossierCard, PersonPosts } from "./dossier-card";
import { SectionHeading, safeHref } from "./dossier-parts";
import { EnrichmentCard } from "./enrichment-card";
import { IdentityCard } from "./identity-card";

const RAW_HANDLE = ["website", "booking", "email"];

function Header({ person, platform, handle }: { person: Person360Person; platform: string; handle?: string }) {
  const name = person.display_name ?? handle ?? "Unknown";
  const fit = person.icp_fit_score != null ? icpFitBand(person.icp_fit_score) : null;
  const conf = confidenceBand(person.confidence);
  return (
    <div className="glass-card rounded-xl p-4 min-w-0">
      <div className="flex flex-wrap items-start gap-3">
        <div className={cn("flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-lg font-semibold", platformTone(platform))} aria-hidden>
          {initialOf(name)}
        </div>
        <div className="min-w-0 flex-1 basis-40">
          <h4 className="text-base font-semibold leading-tight break-words">{name}</h4>
          <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
            <span className={cn("rounded-full px-1.5 py-px text-[10px] font-medium capitalize", platformTone(platform))}>{platform}</span>
            {handle && handle !== name && <span className="break-all">@{handle}</span>}
            {person.company && (
              <span className="inline-flex items-center gap-1">
                <Building2 className="h-3 w-3" />
                {person.company}
              </span>
            )}
            {person.location && (
              <span className="inline-flex items-center gap-1">
                <MapPin className="h-3 w-3" />
                {person.location}
              </span>
            )}
          </div>
        </div>
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        {fit && (
          <span className={cn("rounded-full px-2.5 py-1 text-xs font-medium tabular-nums", fit.tone)}>
            ICP fit {pct(person.icp_fit_score)}% · {fit.label}
          </span>
        )}
        <span className={cn("inline-flex items-center gap-2 rounded-full px-2.5 py-1 text-xs font-medium tabular-nums", conf.tone)} title="How sure we are these profiles are one person">
          <span className="h-1.5 w-12 overflow-hidden rounded-full bg-foreground/10">
            <span className={cn("block h-full rounded-full", conf.bar)} style={{ width: `${pct(person.confidence)}%` }} />
          </span>
          {pct(person.confidence)}% confidence
        </span>
      </div>
      {person.bio && <p className="mt-3 text-sm leading-relaxed text-foreground-soft break-words">{person.bio}</p>}
    </div>
  );
}

function LinkedIdentities({ identities }: { identities: PersonIdentity[] }) {
  return (
    <section>
      <SectionHeading icon={Link2}>Linked identities ({identities.length})</SectionHeading>
      {identities.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-3 text-xs text-muted-foreground">
          No other accounts linked to them yet. Profiles they link from their bio or site show up here.
        </p>
      ) : (
        <ul className="space-y-1.5">
          {identities.map((id) => {
            const href = safeHref(id.profile_url ?? undefined);
            const conf = confidenceBand(id.confidence);
            return (
              <li key={id.id} className="flex min-w-0 items-center gap-2 rounded-lg border border-border px-3 py-2 text-sm">
                <span className={cn("shrink-0 rounded-full px-1.5 py-px text-[10px] font-medium capitalize", platformTone(id.platform))}>{id.platform}</span>
                <span className="min-w-0 flex-1 truncate text-foreground-soft">{RAW_HANDLE.includes(id.platform) ? id.handle : `@${id.handle}`}</span>
                <span className={cn("shrink-0 rounded-full px-1.5 py-px text-[10px] tabular-nums", conf.tone)}>{pct(id.confidence)}%</span>
                {href && (
                  <a href={href} target="_blank" rel="noreferrer noopener" className="shrink-0 text-muted-foreground hover:text-foreground" aria-label={`Open ${id.platform} profile`}>
                    <ExternalLink className="h-3.5 w-3.5" />
                  </a>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

export function Person360Tab({ mentionId, platform }: { mentionId: string; platform: string }) {
  const { data, isLoading, refetch } = useQuery({
    queryKey: [QUERY_KEYS.person360, mentionId],
    queryFn: () => getMentionPerson360(mentionId),
    // Keep checking until the person is enriched and their profile written
    // (it follows enrichment by a minute or so); give up after ~2 minutes.
    refetchInterval: (query) => {
      const d = query.state.data;
      const done = d?.enriched && d.person?.metadata && "dossier" in d.person.metadata;
      // Enriched but no profile after ~45 s: none is coming (cap reached or off).
      const gaveUp = query.state.dataUpdateCount > (d?.enriched ? 15 : 40);
      return done || gaveUp ? false : 3000;
    },
  });

  if (isLoading) {
    return <div className="text-sm text-muted-foreground py-8 text-center">Loading Person360…</div>;
  }

  if (!data?.enriched || !data.person) {
    return (
      <div className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground space-y-3">
        <Users className="h-5 w-5 mx-auto opacity-50" />
        <p>Enrichment runs when this mention qualifies as a lead.</p>
        <Button variant="outline" size="sm" onClick={() => refetch()}>
          Refresh
        </Button>
      </div>
    );
  }

  const posts = data.posts ?? [];
  const handle = data.identities.find((i) => i.platform === platform)?.handle;

  return (
    <div className="space-y-5 min-w-0">
      <Header person={data.person} platform={platform} handle={handle} />
      <DossierCard metadata={data.person.metadata} posts={posts} />
      <IdentityCard metadata={data.person.metadata} />
      <EnrichmentCard metadata={data.person.metadata} />
      <LinkedIdentities identities={data.identities} />
      <PersonPosts posts={posts} current={mentionId} />
    </div>
  );
}
