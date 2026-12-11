import type {
  SearchResult,
  Mention,
  Lead,
  Keyword,
  Reply,
  Document,
  OverviewStats,
  WebhookConfig,
  PaginatedResponse,
  StatusCount,
  TierCount,
  MonitoringProfile,
  ExtensionTokenInfo,
  OnboardingStatus,
  UTMLink,
  ProductAnalysis,
  Person360Response,
  HumanProposal,
  InboxQueueCountsResponse,
  PlatformCount,
  QueueCount,
} from "./types";
import type { LeadStrictness } from "./lead-strictness";

const BASE = "/api/v1";

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    ...init,
  });
  if (!res.ok) {
    const raw = await res.text();
    // Surface the API's clean { "error": "..." } message rather than leaking the
    // raw "<status>: {json}" envelope into the UI.
    let message = raw;
    try {
      const parsed = JSON.parse(raw);
      if (parsed && typeof parsed.error === "string") message = parsed.error;
    } catch {
      // body wasn't JSON — keep the raw text
    }
    throw new Error(message || `Request failed (${res.status})`);
  }
  return res.json();
}

// ─── Mentions ──────────────────────────────────────────

export function listMentions(params?: {
  status?: string;
  platform?: string;
  intent?: string;
  search?: string;
  tier?: string;
  queue?: string;
  action_kind?: string;
  escalation_kind?: string;
  tag?: string;
  sentiment?: string;
  since?: string; // RFC 3339; when the post was written
  until?: string;
  sort?: "recent" | "score"; // default recent: newest post first
  limit?: number;
  offset?: number;
}) {
  const q = new URLSearchParams();
  if (params?.since) q.set("since", params.since);
  if (params?.until) q.set("until", params.until);
  if (params?.status) q.set("status", params.status);
  if (params?.platform) q.set("platform", params.platform);
  if (params?.intent) q.set("intent", params.intent);
  if (params?.search) q.set("search", params.search);
  if (params?.tier) q.set("tier", params.tier);
  if (params?.queue) q.set("queue", params.queue);
  if (params?.action_kind) q.set("action_kind", params.action_kind);
  if (params?.escalation_kind) q.set("escalation_kind", params.escalation_kind);
  if (params?.tag) q.set("tag", params.tag);
  if (params?.sentiment) q.set("sentiment", params.sentiment);
  if (params?.sort) q.set("sort", params.sort);
  if (params?.limit) q.set("limit", String(params.limit));
  if (params?.offset) q.set("offset", String(params.offset));
  const qs = q.toString();
  return request<PaginatedResponse<Mention>>(`/mentions${qs ? `?${qs}` : ""}`);
}

export function getMention(id: string) {
  return request<Mention>(`/mentions/${id}`);
}

export function updateMentionStatus(id: string, status: string, reason?: string) {
  return request<Mention>(`/mentions/${id}/status`, {
    method: "PATCH",
    body: JSON.stringify({ status, reason: reason || undefined }),
  });
}

// scoring: 👍/👎 on a mention — becomes a few-shot scoring example for its listener
export function sendMentionFeedback(id: string, label: "up" | "down", note?: string) {
  return request<{ feedback: { label: string; note: string; profile_id: string | null }; mention: Mention }>(
    `/mentions/${id}/feedback`,
    { method: "POST", body: JSON.stringify({ label, note: note || undefined }) },
  );
}

export function mentionCounts() {
  return request<StatusCount[]>("/mentions/counts");
}

export function mentionTierCounts() {
  return request<TierCount[]>("/mentions/tier-counts");
}

/** Accepts legacy and current queue-counts API shapes. */
export function normalizeQueueCounts(
  raw: InboxQueueCountsResponse | QueueCount[] | null | undefined,
): InboxQueueCountsResponse {
  if (Array.isArray(raw)) {
    const byQueue = Object.fromEntries(raw.map((q) => [q.queue, q.count]));
    const actionCount = (byQueue.auto_flowing ?? 0) + (byQueue.escalations ?? 0);
    const queues: QueueCount[] = [];
    if (actionCount > 0) queues.push({ queue: "action_required", count: actionCount });
    if (byQueue.all != null) queues.push({ queue: "all", count: byQueue.all });
    return {
      queues,
      actions: {
        ready_to_send: byQueue.auto_flowing ?? 0,
        needs_draft: 0,
        needs_review: 0,
      },
    };
  }

  let queues = [...(raw?.queues ?? [])];
  if (!queues.some((q) => q.queue === "action_required")) {
    const auto = queues.find((q) => q.queue === "auto_flowing")?.count ?? 0;
    const esc = queues.find((q) => q.queue === "escalations")?.count ?? 0;
    if (auto > 0 || esc > 0) {
      queues = [
        { queue: "action_required", count: auto + esc },
        ...queues.filter((q) => q.queue !== "auto_flowing" && q.queue !== "escalations"),
      ];
    }
  }

  if (raw?.actions) {
    return { queues, actions: raw.actions };
  }

  return {
    queues,
    actions: {
      ready_to_send: 0,
      needs_draft: raw?.escalations?.needs_draft ?? 0,
      needs_review: raw?.escalations?.flagged ?? 0,
    },
  };
}

/** Backfill counts missing from older API builds. */
async function enrichQueueCounts(base: InboxQueueCountsResponse): Promise<InboxQueueCountsResponse> {
  const queues = [...base.queues];
  let actions = { ...base.actions };

  const hasAll = queues.some((q) => q.queue === "all");
  const actionRow = queues.find((q) => q.queue === "action_required");

  try {
    if (!hasAll) {
      const page = await request<PaginatedResponse<Mention>>("/mentions?queue=all&limit=1");
      queues.push({ queue: "all", count: page.total });
    }
    if (
      actionRow &&
      actions.ready_to_send === 0 &&
      actions.needs_draft === 0 &&
      actions.needs_review === 0
    ) {
      const [ready, draft, review] = await Promise.all([
        request<PaginatedResponse<Mention>>(
          "/mentions?queue=action_required&action_kind=ready_to_send&limit=1",
        ),
        request<PaginatedResponse<Mention>>(
          "/mentions?queue=action_required&action_kind=needs_draft&limit=1",
        ),
        request<PaginatedResponse<Mention>>(
          "/mentions?queue=action_required&action_kind=needs_review&limit=1",
        ),
      ]);
      actions = {
        ...actions, // keeps "older", which this backfill does not count
        ready_to_send: ready.total,
        needs_draft: draft.total,
        needs_review: review.total,
      };
    }
  } catch {
    if (!hasAll) {
      try {
        const page = await request<PaginatedResponse<Mention>>("/mentions?limit=1");
        queues.push({ queue: "all", count: page.total });
      } catch {
        /* keep */
      }
    }
  }

  return { queues, actions };
}

export async function mentionQueueCounts() {
  const raw = await request<InboxQueueCountsResponse | QueueCount[]>("/mentions/queue-counts");
  return enrichQueueCounts(normalizeQueueCounts(raw));
}

export async function mentionPlatformCounts(params?: {
  queue?: string;
  action_kind?: string;
  status?: string;
  intent?: string;
  search?: string;
  tag?: string;
  sentiment?: string;
  since?: string;
}) {
  const q = new URLSearchParams();
  if (params?.since) q.set("since", params.since);
  if (params?.queue) q.set("queue", params.queue);
  if (params?.tag) q.set("tag", params.tag);
  if (params?.sentiment) q.set("sentiment", params.sentiment);
  if (params?.action_kind) q.set("action_kind", params.action_kind);
  if (params?.status) q.set("status", params.status);
  if (params?.intent) q.set("intent", params.intent);
  if (params?.search) q.set("search", params.search);
  const qs = q.toString();
  try {
    return await request<PlatformCount[]>(`/mentions/platform-counts${qs ? `?${qs}` : ""}`);
  } catch {
    // Older API builds lack this route — inbox still works without platform pills.
    return [];
  }
}

export function listProposals(params?: { status?: string; limit?: number }) {
  const q = new URLSearchParams();
  if (params?.status) q.set("status", params.status);
  if (params?.limit) q.set("limit", String(params.limit));
  const qs = q.toString();
  return request<HumanProposal[]>(`/proposals${qs ? `?${qs}` : ""}`);
}

export function proposalCounts() {
  return request<StatusCount[]>("/proposals/counts");
}

export function updateProposalStatus(id: string, status: "accepted" | "dismissed" | "pending") {
  return request<HumanProposal>(`/proposals/${id}/status`, {
    method: "PATCH",
    body: JSON.stringify({ status }),
  });
}

// ─── Profiles (Pain-Point Monitoring) ─────────────────

export function listProfiles() {
  return request<MonitoringProfile[]>("/profiles");
}

export function getProfile(id: string) {
  return request<MonitoringProfile>(`/profiles/${id}`);
}

export function createProfile(data: {
  name: string;
  description?: string;
  pain_points?: string[];
  looks_for?: string;
  skips?: string;
}) {
  return request<MonitoringProfile>("/profiles", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export function updateProfile(
  id: string,
  data: {
    name?: string;
    description?: string;
    pain_points?: string[];
    is_active?: boolean;
    looks_for?: string;
    skips?: string;
  },
) {
  return request<MonitoringProfile>(`/profiles/${id}`, {
    method: "PUT",
    body: JSON.stringify(data),
  });
}

export function deleteProfile(id: string) {
  return request<{ status: string }>(`/profiles/${id}`, { method: "DELETE" });
}

// ─── Leads ─────────────────────────────────────────────

export function listLeads(params?: {
  stage?: string;
  limit?: number;
  offset?: number;
}) {
  const q = new URLSearchParams();
  if (params?.stage) q.set("stage", params.stage);
  if (params?.limit) q.set("limit", String(params.limit));
  if (params?.offset) q.set("offset", String(params.offset));
  const qs = q.toString();
  return request<PaginatedResponse<Lead>>(`/leads${qs ? `?${qs}` : ""}`);
}

export function getLead(id: string) {
  return request<Lead>(`/leads/${id}`);
}

/** The pipeline lead made from a post, or null when there is none yet. */
export function leadByMention(mentionId: string) {
  return request<Lead | null>(`/leads/by-mention/${mentionId}`);
}

export function updateLeadStage(id: string, stage: string) {
  return request<Lead>(`/leads/${id}/stage`, {
    method: "PATCH",
    body: JSON.stringify({ stage }),
  });
}

export function createLead(data: Partial<Lead>) {
  return request<Lead>("/leads", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export function leadCounts() {
  return request<StatusCount[]>("/leads/counts");
}

// ─── Keywords ──────────────────────────────────────────

export function listKeywords() {
  return request<Keyword[]>("/keywords");
}

export function createKeyword(data: {
  term: string;
  platforms?: string[];
  match_type?: string;
  negative_terms?: string[];
  subreddits?: string[];
}) {
  return request<Keyword>("/keywords", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export function updateKeyword(
  id: string,
  data: Partial<Keyword & { is_active: boolean }>,
) {
  return request<Keyword>(`/keywords/${id}`, {
    method: "PUT",
    body: JSON.stringify(data),
  });
}

export function deleteKeyword(id: string) {
  return request<{ status: string }>(`/keywords/${id}`, { method: "DELETE" });
}

// ─── Replies ───────────────────────────────────────────

export function listReplies(mentionId: string) {
  return request<Reply[]>(`/mentions/${mentionId}/replies`);
}

export function createReply(mentionId: string, content: string) {
  return request<Reply>("/replies", {
    method: "POST",
    body: JSON.stringify({ mention_id: mentionId, content }),
  });
}

export function updateReplyContent(id: string, content: string) {
  return request<Reply>(`/replies/${id}/content`, {
    method: "PATCH",
    body: JSON.stringify({ content }),
  });
}

export function updateReplyStatus(id: string, status: string) {
  return request<Reply>(`/replies/${id}/status`, {
    method: "PATCH",
    body: JSON.stringify({ status }),
  });
}

/** The customer posted the reply themselves; postedURL is their comment's link (optional). */
export function markReplyPosted(id: string, postedURL?: string) {
  return request<Reply>(`/replies/${id}/status`, {
    method: "PATCH",
    body: JSON.stringify({ status: "posted", posted_url: postedURL || undefined }),
  });
}

export function approveReply(
  id: string,
  opts?: { destination_url?: string; append_short_url?: boolean },
) {
  return request<Reply>(`/replies/${id}/status`, {
    method: "PATCH",
    body: JSON.stringify({
      status: "approved",
      destination_url: opts?.destination_url || undefined,
      append_short_url: opts?.append_short_url ?? true,
    }),
  });
}

// ─── Documents (Knowledge Base) ────────────────────────

export function listDocuments() {
  return request<Document[]>("/documents");
}

export function getDocument(id: string) {
  return request<Document>(`/documents/${id}`);
}

export function createDocument(data: {
  title: string;
  content: string;
  content_type?: string;
  source_url?: string;
}) {
  return request<Document>("/documents", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export function updateDocument(
  id: string,
  data: { title?: string; content?: string },
) {
  return request<Document>(`/documents/${id}`, {
    method: "PUT",
    body: JSON.stringify(data),
  });
}

export function deleteDocument(id: string) {
  return request<{ status: string }>(`/documents/${id}`, { method: "DELETE" });
}

// ─── Analytics ─────────────────────────────────────────

export function analyticsOverview() {
  return request<OverviewStats>("/analytics/overview");
}

export function mentionsPerDay() {
  return request<{ day: string; count: number }[]>(
    "/analytics/mentions-per-day",
  );
}

export function mentionsPerPlatform() {
  return request<{ platform: string; count: number }[]>(
    "/analytics/mentions-per-platform",
  );
}

export function mentionsPerIntent() {
  return request<{ intent: string; count: number }[]>(
    "/analytics/mentions-per-intent",
  );
}

export function conversionFunnel() {
  return request<{ stage: string; count: number }[]>(
    "/analytics/conversion-funnel",
  );
}

export function topKeywords() {
  return request<{ term: string; mention_count: number }[]>(
    "/analytics/top-keywords",
  );
}

export function scoringPrecision() {
  return request<
    {
      score_band: string;
      total: number;
      spam_count: number;
      archived_count: number;
      replied_count: number;
      reject_rate: number;
    }[]
  >("/analytics/scoring-precision");
}

export function replyAttribution() {
  return request<{
    replies_approved: number;
    replies_posted: number;
    utm_clicks: number;
    utm_signups: number;
  }>("/analytics/reply-attribution");
}

export interface PayoffTotal {
  key: string;
  replies: number;
  clicks: number;
  signups: number;
}

export interface ReplyPayoffRow {
  reply_id: string;
  mention_id: string;
  platform: string;
  title: string;
  thread_url: string;
  keyword: string;
  posted_at: string | null;
  posted_url: string;
  clicks: number;
  signups: number;
}

/** "Replies that paid off": posted replies with their clicks and sign-ups (90 days). */
export function replyPayoff() {
  return request<{
    totals: PayoffTotal;
    replies: ReplyPayoffRow[];
    by_platform: PayoffTotal[];
    by_keyword: PayoffTotal[];
  }>("/analytics/reply-payoff");
}

export function recordUTMConversion(
  code: string,
  data?: { event_type?: string; revenue_cents?: number },
) {
  return request<UTMLink>(`/utm-links/${code}/conversion`, {
    method: "POST",
    body: JSON.stringify(data ?? { event_type: "signup" }),
  });
}

// ─── Notifications (Webhooks) ──────────────────────────

export function getWebhookConfig() {
  return request<WebhookConfig>("/notifications/webhooks");
}

export function saveWebhookConfig(config: WebhookConfig) {
  return request<WebhookConfig>("/notifications/webhooks", {
    method: "PUT",
    body: JSON.stringify(config),
  });
}

export function testWebhook(channel: string, webhookUrl: string) {
  return request<{ status: string }>("/notifications/webhooks/test", {
    method: "POST",
    body: JSON.stringify({ channel, webhook_url: webhookUrl }),
  });
}

// ─── Outbound integrations (signed webhook, HubSpot, Attio) ───

export interface IntegrationsStatus {
  webhook_url: string;
  webhook_secret_set: boolean;
  hubspot_connected: boolean;
  attio_connected: boolean;
}

/** Omitted field = unchanged; empty string = remove. */
export interface IntegrationsUpdate {
  webhook_url?: string;
  webhook_secret?: string;
  hubspot_token?: string;
  attio_token?: string;
}

export function getIntegrations() {
  return request<IntegrationsStatus>("/settings/integrations");
}

export function saveIntegrations(update: IntegrationsUpdate) {
  return request<IntegrationsStatus>("/settings/integrations", {
    method: "PUT",
    body: JSON.stringify(update),
  });
}

export function testIntegrationWebhook() {
  return request<{ ok: boolean }>("/settings/integrations/test-webhook", { method: "POST" });
}

// ─── Auth (built-in: email/password + Google/GitHub OAuth) ───

export interface AuthResponse {
  user_id: string;
  workspace_id: string;
  email: string;
  name: string;
  role: string;
}

/** Register returns the user, or `verification_required` when email must be confirmed first. */
export type RegisterResponse = AuthResponse | { verification_required: true; email: string };

/** Which sign-in methods this server offers. */
export interface AuthProviders {
  google: boolean;
  github: boolean;
  oidc?: boolean;
  /** Keycloak IdP aliases reachable via /auth/oidc?idp=<alias>. */
  oidc_idps?: string[];
  password: boolean;
  email_verification: boolean;
}

/** Auth error that keeps the API's machine-readable `code` (e.g. "email_unverified"). */
export class AuthError extends Error {
  readonly status: number;
  readonly code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function authRequest<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    method: body === undefined ? "GET" : "POST",
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data: { error?: string; code?: string } = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new AuthError(data.error ?? `Request failed (${res.status})`, res.status, data.code);
  }
  return data as T;
}

export const getAuthProviders = () => authRequest<AuthProviders>("/auth/providers");

export const registerWithEmail = (email: string, password: string, name: string) =>
  authRequest<RegisterResponse>("/auth/register", { email, password, name });

export const loginWithEmail = (email: string, password: string) =>
  authRequest<AuthResponse>("/auth/login", { email, password });

export const resendVerification = (email: string) =>
  authRequest<{ status: string }>("/auth/resend-verification", { email });

export const forgotPassword = (email: string) =>
  authRequest<{ status: string }>("/auth/forgot-password", { email });

export const resetPassword = (token: string, password: string) =>
  authRequest<{ status: string }>("/auth/reset-password", { token, password });

// ─── AI (Intent Classification + Reply Drafting) ──────

export interface ClassifyResponse {
  mention: Mention;
  reasoning: string;
}

export interface DraftReplyResponse {
  reply?: Reply;
  tone?: string;
  template_style?: string;
  // Absent when the reply drafter runs asynchronously: that response is an
  // acknowledgement ({status: "queued"}), not a verdict. Optional so a queued
  // response cannot be misread as "should_reply: false".
  should_reply?: boolean;
  reason?: string;
  awareness_level?: string;
  thread_context_used?: boolean;
  /** "queued" when the draft was handed to the async drafter worker. */
  status?: string;
}

export function classifyMention(id: string) {
  return request<ClassifyResponse>(`/mentions/${id}/classify`, {
    method: "POST",
  });
}

export function draftReply(id: string, responseProfileId?: string) {
  return request<DraftReplyResponse>(`/mentions/${id}/draft-reply`, {
    method: "POST",
    // voice: optional response profile; omitted = workspace default
    body: JSON.stringify(responseProfileId ? { response_profile_id: responseProfileId } : {}),
  });
}

export function getMentionPerson360(id: string) {
  return request<Person360Response>(`/mentions/${id}/person360`);
}

// ─── Settings (BYOK API Keys) ─────────────────────────

export interface APIKeyStatus {
  provider: string;
  is_set: boolean;
  masked_key?: string;
}

export function getAPIKeys() {
  return request<APIKeyStatus[]>("/settings/api-keys");
}

export function saveAPIKey(provider: string, apiKey: string) {
  return request<APIKeyStatus>("/settings/api-keys", {
    method: "PUT",
    body: JSON.stringify({ provider, api_key: apiKey }),
  });
}

export function deleteAPIKey(provider: string) {
  return request<APIKeyStatus>("/settings/api-keys", {
    method: "DELETE",
    body: JSON.stringify({ provider }),
  });
}


// ─── LLM Router (BYOK) ─────────────────────────────────

export interface LLMModelTarget {
  provider: string;
  model: string;
  base_url?: string;
}

export interface LLMProviderStatus {
  provider: string;
  display_name: string;
  capabilities: string[];
  default_model?: string;
  recommended_models?: string[];
  is_set: boolean;
  masked_key?: string;
  key_source?: string;
  base_url?: string;
  enabled: boolean;
}

export interface LLMHealthStatus {
  ready: boolean;
  chat_ok: boolean;
  strong_ok: boolean;
  embed_ok: boolean;
  warnings: string[];
}

export interface LLMConfigResponse {
  providers: LLMProviderStatus[];
  models: Record<string, LLMModelTarget>;
  routing: Record<string, string>;
  fallbacks: Record<string, LLMModelTarget[]>;
  health: LLMHealthStatus;
}

export interface LLMUsageRow {
  task: string;
  provider: string;
  model: string;
  calls: number;
  errors: number;
  fallbacks: number;
  total_tokens: number;
  estimated_cost_usd: string;
  last_used_at: string;
}

export function getLLMConfig() {
  return request<LLMConfigResponse>("/llm/config");
}

export function saveLLMConfig(data: {
  models?: Record<string, LLMModelTarget>;
  routing?: Record<string, string>;
  fallbacks?: Record<string, LLMModelTarget[]>;
}) {
  return request<LLMConfigResponse>("/llm/config", {
    method: "PUT",
    body: JSON.stringify(data),
  });
}

export function saveLLMProviderKey(provider: string, apiKey: string, baseUrl?: string) {
  return request<LLMProviderStatus>(`/llm/providers/${provider}/key`, {
    method: "PUT",
    body: JSON.stringify({ api_key: apiKey, base_url: baseUrl ?? "" }),
  });
}

export function deleteLLMProviderKey(provider: string) {
  return request<LLMProviderStatus>(`/llm/providers/${provider}/key`, {
    method: "DELETE",
  });
}

export function verifyLLMProvider(provider: string) {
  return request<{ status: string }>(`/llm/providers/${provider}/verify`, {
    method: "POST",
  });
}

export function getLLMUsage() {
  return request<LLMUsageRow[]>("/llm/usage");
}

// ─── Chrome Extension Token ───────────────────────────

export function getExtensionToken() {
  return request<ExtensionTokenInfo>("/settings/extension-token");
}

export function rotateExtensionToken(name?: string) {
  return request<{ token: string; name: string; created_at: string }>(
    "/settings/extension-token",
    { method: "POST", body: JSON.stringify({ name: name ?? "Default" }) },
  );
}

export interface ExtensionDownloadStatus {
  available: boolean;
  filename?: string;
  size?: number;
  reason?: string;
}

/** Whether this instance has a packaged extension build available to download. */
export function getExtensionDownloadStatus() {
  return request<ExtensionDownloadStatus>("/extension/download/status");
}

export function revokeExtensionToken() {
  return request<{ status: string }>("/settings/extension-token", {
    method: "DELETE",
  });
}

// ─── mcp: workspace API keys (MCP server + public REST) ─────

export type APIKeyScope = "read" | "write";

export interface WorkspaceAPIKey {
  id: string;
  name: string;
  prefix: string;
  scopes: APIKeyScope[];
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
  revoked: boolean;
}

export interface AgentTool {
  name: string;
  description: string;
  scope: APIKeyScope;
}

export function listWorkspaceAPIKeys() {
  return request<{ data: WorkspaceAPIKey[] }>("/workspace-api-keys");
}

export function createWorkspaceAPIKey(name: string, scopes: APIKeyScope[]) {
  return request<{ key: WorkspaceAPIKey; secret: string }>("/workspace-api-keys", {
    method: "POST",
    body: JSON.stringify({ name, scopes }),
  });
}

export function revokeWorkspaceAPIKey(id: string) {
  return request<WorkspaceAPIKey>(`/workspace-api-keys/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export function listAgentTools() {
  return request<{ data: AgentTool[] }>("/workspace-api-keys/tools");
}

// ─── Onboarding ────────────────────────────────────────

export function getOnboardingStatus() {
  return request<OnboardingStatus>("/settings/onboarding");
}

export function updateOnboarding(data: { step?: number; completed?: boolean }) {
  return request<OnboardingStatus>("/settings/onboarding", {
    method: "PATCH",
    body: JSON.stringify(data),
  });
}

export function analyzeProductURL(url: string) {
  return request<ProductAnalysis>("/settings/onboarding/analyze-url", {
    method: "POST",
    body: JSON.stringify({ url }),
  });
}

export function completeOnboarding(data: {
  product_name: string;
  description: string;
  pain_points: string[];
  keywords: string[];
  platforms: string[];
  subreddits: string[];
}) {
  return request<{ status: string; profile_id: string }>("/settings/onboarding/complete", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

// ─── Onboarding v2 (brand profile, listener builder, first value) ──

export function getBrandProfile() {
  return request<import("@/components/onboarding/types").BrandProfile>("/brand-profile");
}

export function saveBrandProfile(bp: import("@/components/onboarding/types").BrandProfile) {
  return request<import("@/components/onboarding/types").BrandProfile>("/brand-profile", {
    method: "PUT",
    body: JSON.stringify(bp),
  });
}

export function sendSampleFeedback(data: {
  goal: string;
  url: string;
  text: string;
  platform: string;
  label: "up" | "down";
}) {
  return request<{ id: string }>("/onboarding/listeners/feedback", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export function completeOnboardingWithListeners(data: {
  brand_profile: import("@/components/onboarding/types").BrandProfile;
  listeners: import("@/components/onboarding/types").Proposal[];
  subreddits: string[];
}) {
  return request<{ status: string; profile_ids?: string[]; keywords_created?: number; already_completed?: boolean }>(
    "/onboarding/complete",
    { method: "POST", body: JSON.stringify(data) },
  );
}

export function getFirstValue() {
  return request<import("@/components/onboarding/types").FirstValue>("/onboarding/first-value");
}

export function getSetupStatus() {
  return request<import("@/lib/setup-status").SetupStatus>("/onboarding/setup-status");
}

// ─── UTM Tracking Links ────────────────────────────────

export function listUTMLinks() {
  return request<UTMLink[]>("/utm-links");
}

export function createUTMLink(data: {
  destination_url: string;
  utm_source: string;
  utm_campaign?: string;
  utm_medium?: string;
  utm_content?: string;
}) {
  return request<UTMLink>("/utm-links", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export function deleteUTMLink(id: string) {
  return request<{ status: string }>(`/utm-links/${id}`, { method: "DELETE" });
}

// ─── Response profiles (voice) ─────────────────────────
export type ResponseGoal =
  | "drive_conversion"
  | "build_relationship"
  | "ask_for_info"
  | "handle_feedback"
  | "support"
  | "custom";
export type ReplyLength = "short" | "medium" | "long";
export type BrandPlug = "none" | "low" | "medium" | "high";
export type ExamplePlatform = "reddit" | "x" | "linkedin" | "bluesky" | "hackernews";

export interface ResponseProfileInput {
  name: string;
  goal: ResponseGoal;
  special_instructions: string;
  tone: number;
  length: ReplyLength;
  assertiveness: number;
  brand_plug: BrandPlug;
  cta_goal: string;
  destination_url: string;
  examples: Partial<Record<ExamplePlatform, string>>;
}

export interface ResponseProfile extends ResponseProfileInput {
  id: string;
  is_default: boolean;
  created_at: string;
  updated_at: string;
}

export function listResponseProfiles(): Promise<ResponseProfile[]> {
  return request<ResponseProfile[]>("/response-profiles");
}

export function createResponseProfile(data: ResponseProfileInput): Promise<ResponseProfile> {
  return request<ResponseProfile>("/response-profiles", { method: "POST", body: JSON.stringify(data) });
}

export function updateResponseProfile(id: string, data: ResponseProfileInput): Promise<ResponseProfile> {
  return request<ResponseProfile>(`/response-profiles/${id}`, { method: "PUT", body: JSON.stringify(data) });
}

export function deleteResponseProfile(id: string): Promise<{ status: string }> {
  return request<{ status: string }>(`/response-profiles/${id}`, { method: "DELETE" });
}

export function setDefaultResponseProfile(id: string): Promise<ResponseProfile> {
  return request<ResponseProfile>(`/response-profiles/${id}/default`, { method: "POST" });
}

// ─── Digests (P1 #13) ──────────────────────────────────

export interface DigestSettings {
  daily_enabled: boolean;
  daily_time: string;
  weekly_enabled: boolean;
  weekly_day: string;
  timezone: string;
  recipients: string[];
  channels: ("email" | "slack")[];
}

export function getDigestSettings() {
  return request<DigestSettings>("/settings/digests");
}

export function saveDigestSettings(settings: DigestSettings) {
  return request<DigestSettings>("/settings/digests", {
    method: "PUT",
    body: JSON.stringify(settings),
  });
}

// ─── Draft settings ────────────────────────────────────
export interface DraftSettings {
  /** One result or customer the product can stand behind; "" = drafts mention none. */
  proof_point: string;
  /** Closes outreach emails as written; "" = no signature. */
  sign_off: string;
  /** Tracked short link in public replies. Off unless switched on. */
  public_reply_links: boolean;
  /** Replies drafted unasked per day (free); 0 = off. */
  auto_draft_daily: number;
}

export function getDraftSettings() {
  return request<DraftSettings>("/settings/drafts");
}

export function saveDraftSettings(settings: DraftSettings) {
  return request<DraftSettings>("/settings/drafts", {
    method: "PUT",
    body: JSON.stringify(settings),
  });
}

// ─── Lead strictness ───────────────────────────────────
export interface LeadStrictnessSetting {
  strictness: LeadStrictness;
  /** The lowest score that is a lead at this level. */
  min_score: number;
}

export function getLeadStrictness() {
  return request<LeadStrictnessSetting>("/settings/lead-strictness");
}

export function saveLeadStrictness(strictness: LeadStrictness) {
  return request<LeadStrictnessSetting>("/settings/lead-strictness", {
    method: "PUT",
    body: JSON.stringify({ strictness }),
  });
}

// Returns rendered HTML (not JSON), so it bypasses request().
export async function previewDigest(kind: "daily" | "weekly"): Promise<string> {
  const res = await fetch(`${BASE}/settings/digests/preview?kind=${kind}`, { method: "POST" });
  if (!res.ok) throw new Error(`Preview failed (${res.status})`);
  return res.text();
}

/** Global search across the workspace's people and posts (2-100 characters). */
export const globalSearch = (q: string) => request<SearchResult>(`/search?q=${encodeURIComponent(q)}`);
