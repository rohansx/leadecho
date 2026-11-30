import { request } from "./api";

export type TeamRole = "admin" | "editor" | "viewer";

export interface TeamMember {
  id: string;
  name: string;
  email: string;
  role: TeamRole;
  created_at: string;
}

export interface TeamInvite {
  id: string;
  email: string;
  role: TeamRole;
  invited_by: string;
  created_at: string;
  expires_at: string;
}

export interface TeamState {
  members: TeamMember[];
  invites: TeamInvite[]; // empty for non-admins
  seat_limit: number; // 0 = unlimited (self-host)
  seats_used: number;
  plan: string;
  me: string;
}

export interface InviteResult {
  email: string;
  role: TeamRole;
  emailed: boolean;
  link?: string; // only when no email went out
}

export interface InviteInfo {
  email: string;
  role: TeamRole;
  workspace_name: string;
  invited_by: string;
}

export const TEAM_KEY = ["team"];

export const ROLE_HELP: Record<TeamRole, string> = {
  admin: "Everything, including team, billing and settings",
  editor: "Work leads, replies and keywords",
  viewer: "Read-only",
};

const json = (body: unknown) => ({ body: JSON.stringify(body) });

export const getTeam = () => request<TeamState>("/team");
export const inviteMember = (email: string, role: TeamRole) =>
  request<InviteResult>("/team/invites", { method: "POST", ...json({ email, role }) });
export const revokeInvite = (id: string) => request<{ ok: boolean }>(`/team/invites/${id}`, { method: "DELETE" });
export const setMemberRole = (id: string, role: TeamRole) =>
  request<{ ok: boolean }>(`/team/members/${id}`, { method: "PATCH", ...json({ role }) });
export const removeMember = (id: string) => request<{ ok: boolean }>(`/team/members/${id}`, { method: "DELETE" });

export const getInvite = (token: string) => request<InviteInfo>(`/auth/invite?token=${encodeURIComponent(token)}`);
export const acceptInvite = (token: string, name: string, password: string) =>
  request<unknown>("/auth/invite/accept", { method: "POST", ...json({ token, name, password }) });
