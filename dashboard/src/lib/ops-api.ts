// ops: operator console API (server-side email allowlist; 403 for everyone else).
import { request } from "./api";
import type { ManualScan, ScanKind } from "./ops-scan";

export interface Spend {
  treg_usd: number;
  treg_calls: number;
  ai_usd: number;
}

export interface OpsOverview {
  treg_balance_usd?: number;
  treg_balance_error?: string;
  spend_today: Spend;
  spend_30d: Spend;
  paid_data_paused: boolean;
  credits_enforced: boolean;
}

export interface OpsWorkspace {
  id: string;
  name: string;
  owner_email: string;
  created_at: string;
  plan: "free" | "solo" | "starter" | "pro";
  plan_source: "free" | "dodo" | "comp" | "trial";
  credit_balance: number;
  keyword_limit: number;
  active_keywords: number;
  /** Platforms the active keywords search that this workspace can't: skipped on every scan. */
  locked_platforms: string[] | null;
  paid_data: boolean;
  scanning_paused: boolean;
  manual_scan: ManualScan | null;
  dodo_subscription: boolean;
  plan_renews_at: string | null;
  last_post_at: string;
  credits_used_30d: number;
  treg_usd_30d: number;
  ai_usd_30d: number;
}

export interface OpsAuditEntry {
  actor_email: string;
  action: string;
  workspace_name: string;
  detail: Record<string, unknown>;
  created_at: string;
}

export const OPS_KEYS = {
  me: ["ops", "me"],
  overview: ["ops", "overview"],
  workspaces: ["ops", "workspaces"],
  audit: ["ops", "audit"],
  tempAccounts: ["ops", "temp-accounts"],
};

export const opsMe = () => request<{ ops: boolean }>("/ops/me");
export const getOpsOverview = () => request<OpsOverview>("/ops/overview");
export const listOpsWorkspaces = () => request<{ data: OpsWorkspace[] }>("/ops/workspaces");
export const listOpsAudit = () => request<{ data: OpsAuditEntry[] }>("/ops/audit");

const post = (path: string, body: unknown) =>
  request<{ ok: boolean }>(path, { method: "POST", body: JSON.stringify(body) });

/** Keyword judge on every workspace now: Pro workspaces are topped up to 30 keywords and searched,
 * then reviewed; tested scoring rules are applied and recent posts re-scored. */
export const improveAll = () => request<{ requested: number }>("/ops/improve-all", { method: "POST", body: "{}" });
export const setPaidDataPaused = (paused: boolean) => post("/ops/paid-data-paused", { paused });
export const setWorkspacePlan = (id: string, plan: string) => post(`/ops/workspaces/${id}/plan`, { plan });
export const adjustCredits = (id: string, delta: number, note: string) => post(`/ops/workspaces/${id}/credits`, { delta, note });
export const setPaidData = (id: string, enabled: boolean) => post(`/ops/workspaces/${id}/paid-data`, { enabled });
export const setScanning = (id: string, paused: boolean) => post(`/ops/workspaces/${id}/scanning`, { paused });
export const scanNow = (id: string, kind: ScanKind) => post(`/ops/workspaces/${id}/scan`, { kind });

// Temporary (claimable) accounts and their Lobby claim links.
export interface TempAccount {
  user_id: string;
  email: string;
  name: string;
  workspace_id: string;
  workspace_name: string;
  created_at: string;
}

export interface ClaimLink {
  id: string;
  claim_url: string;
  state: string;
}

export const listTempAccounts = () =>
  request<{ data: TempAccount[]; lobby_configured: boolean }>("/ops/temp-accounts");
export const createTempAccount = (body: { email: string; password: string; name: string; skip_verification: boolean }) =>
  request<{ user_id: string; workspace_id: string; email: string; keycloak: boolean }>("/ops/temp-accounts", { method: "POST", body: JSON.stringify(body) });
export const deleteTempAccount = (userId: string) =>
  request<{ ok: boolean }>(`/ops/temp-accounts/${userId}`, { method: "DELETE" });
export const createClaimLink =(userId: string, body: { label: string; email: string }) =>
  request<ClaimLink>(`/ops/temp-accounts/${userId}/claim`, { method: "POST", body: JSON.stringify(body) });

export const usd =(n: number) => (n >= 1 ? `$${n.toFixed(2)}` : `$${n.toFixed(3)}`);
