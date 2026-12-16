
// PostHog is off unless VITE_POSTHOG_KEY is set at build time.
const KEY = import.meta.env.VITE_POSTHOG_KEY as string | undefined;
const HOST = (import.meta.env.VITE_POSTHOG_HOST as string | undefined) || "https://us.i.posthog.com";

// Verify/reset links carry single-use tokens in the query string: never send it.
function stripQuery(url: unknown): unknown {
  if (typeof url !== "string") return url;
  const i = url.indexOf("?");
  return i === -1 ? url : url.slice(0, i);
}

// Replays record the page URL in rrweb "meta" frames (type 4); /invite?token=
// would otherwise land in every recording of that page.
export function stripSnapshotUrls(frames: unknown): void {
  if (!Array.isArray(frames)) return;
  for (const f of frames) {
    const data = (f as { type?: number; data?: { href?: unknown } } | null)?.data;
    if (data && typeof data.href === "string") data.href = stripQuery(data.href) as string;
  }
}

// Loaded on demand so the library stays out of the first-paint bundle. Calls
// chain on one promise, so init always runs before identify/reset.
let loaded: Promise<typeof import("posthog-js").default> | undefined;
const posthog = () => (loaded ??= import("posthog-js").then((m) => m.default));

export function initAnalytics(): void {
  if (!KEY) return;
  const key = KEY;
  void posthog().then((ph) => ph.init(key, {
    api_host: HOST,
    // api_host may be our own /lx proxy (nginx.standalone.conf); links to the
    // PostHog app (toolbar) still need the real UI host.
    ui_host: "https://eu.posthog.com",
    person_profiles: "identified_only",
    capture_pageview: "history_change",
    // Where people drop off and what confuses them: time on page, clicks that do
    // nothing, heatmaps, and uncaught errors. Autocapture and rage clicks are on by default.
    capture_pageleave: true,
    capture_dead_clicks: true,
    enable_heatmaps: true,
    capture_exceptions: true,
    // Session replay is switched on in the PostHog project settings. Every input
    // is masked (passwords, API keys, invite and reset forms).
    session_recording: {
      maskAllInputs: true,
      // If network capture is turned on, keep tokens out of recorded request URLs.
      maskCapturedNetworkRequestFn: (req) => ({ ...req, name: stripQuery(req.name) as string }),
    },
    before_send: (event) => {
      if (!event) return event;
      for (const k of ["$current_url", "$referrer", "$initial_current_url", "$initial_referrer"]) {
        if (k in event.properties) event.properties[k] = stripQuery(event.properties[k]);
      }
      if (event.event === "$snapshot") stripSnapshotUrls(event.properties.$snapshot_data);
      return event;
    },
  }));
}

// Identify by internal ids only: no email or name goes to PostHog.
export function identifyUser(userId: string, workspaceId: string): void {
  if (!KEY) return;
  void posthog().then((ph) => ph.identify(userId, { workspace_id: workspaceId }));
}

export function resetAnalytics(): void {
  if (!KEY) return;
  void posthog().then((ph) => ph.reset());
}

// A named product event, e.g. how far visitors watch the launch video.
export function track(event: string, props?: Record<string, string | number>): void {
  if (!KEY) return;
  void posthog().then((ph) => ph.capture(event, props));
}
