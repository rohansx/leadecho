import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, Trash2, UserPlus, X } from "lucide-react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAuth } from "@/lib/auth";
import {
  ROLE_HELP,
  TEAM_KEY,
  getTeam,
  inviteMember,
  removeMember,
  revokeInvite,
  setMemberRole,
  type TeamRole,
} from "@/lib/team-api";

const ROLES: TeamRole[] = ["admin", "editor", "viewer"];
const selectClass = "h-8 rounded-lg border border-border bg-background px-2 text-xs";
const roleLabel = (r: TeamRole) => r[0].toUpperCase() + r.slice(1);

function errText(e: unknown) {
  return e instanceof Error ? e.message : "Something went wrong";
}

export function TeamCard() {
  const qc = useQueryClient();
  const { user } = useAuth();
  const admin = user?.role === "admin";
  const team = useQuery({ queryKey: TEAM_KEY, queryFn: getTeam });
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<TeamRole>("editor");
  const [link, setLink] = useState("");
  const refresh = () => qc.invalidateQueries({ queryKey: TEAM_KEY });

  const invite = useMutation({
    mutationFn: () => inviteMember(email, role),
    onSuccess: (r) => {
      setEmail("");
      setLink(r.link ?? "");
      refresh();
    },
  });
  const change = useMutation({
    mutationFn: ({ id, role }: { id: string; role: TeamRole }) => setMemberRole(id, role),
    onSuccess: refresh,
  });
  const remove = useMutation({ mutationFn: removeMember, onSuccess: refresh });
  const revoke = useMutation({ mutationFn: revokeInvite, onSuccess: refresh });
  const error = [invite, change, remove, revoke].find((m) => m.isError)?.error;

  const t = team.data;
  const full = !!t && t.seat_limit > 0 && t.seats_used >= t.seat_limit;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Team</CardTitle>
        <CardDescription>
          People who work in this workspace. They share its leads, keywords and credits.
          {t && t.seat_limit > 0 && (
            <>
              {" "}
              {t.seats_used} of {t.seat_limit} {t.seat_limit === 1 ? "seat" : "seats"} used, counting invites.
            </>
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-5">
        {team.isLoading && <p className="text-sm text-muted-foreground">Loading…</p>}
        {team.isError && <p className="text-sm text-destructive">{errText(team.error)}</p>}

        {t && (
          <ul className="divide-y divide-border rounded-lg border border-border">
            {t.members.map((m) => (
              <li key={m.id} className="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5 text-sm">
                <div className="min-w-0">
                  <p className="truncate font-medium">
                    {m.name}
                    {m.id === t.me && <span className="ml-1.5 text-xs font-normal text-muted-foreground">(you)</span>}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">{m.email}</p>
                </div>
                {admin && m.id !== t.me ? (
                  <div className="flex items-center gap-1.5">
                    <select
                      aria-label={`Role for ${m.name}`}
                      className={selectClass}
                      value={m.role}
                      disabled={change.isPending}
                      onChange={(e) => change.mutate({ id: m.id, role: e.target.value as TeamRole })}
                    >
                      {ROLES.map((r) => (
                        <option key={r} value={r}>{roleLabel(r)}</option>
                      ))}
                    </select>
                    <button
                      type="button"
                      aria-label={`Remove ${m.name}`}
                      className="rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-destructive"
                      disabled={remove.isPending}
                      onClick={() => {
                        if (window.confirm(`Remove ${m.name} from this workspace? Their account is deleted; leads and replies stay.`)) {
                          remove.mutate(m.id);
                        }
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ) : (
                  <span className="text-xs text-muted-foreground">{roleLabel(m.role)}</span>
                )}
              </li>
            ))}
            {t.invites.map((i) => (
              <li key={i.id} className="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5 text-sm">
                <div className="min-w-0">
                  <p className="truncate">{i.email}</p>
                  <p className="text-xs text-muted-foreground">
                    Invited as {roleLabel(i.role)} · expires {new Date(i.expires_at).toLocaleDateString()}
                  </p>
                </div>
                <button
                  type="button"
                  className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
                  onClick={() => revoke.mutate(i.id)}
                  disabled={revoke.isPending}
                >
                  <X className="h-3 w-3" /> Cancel invite
                </button>
              </li>
            ))}
          </ul>
        )}

        {admin && t && (
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault();
              invite.mutate();
            }}
          >
            <p className="text-sm font-medium">Invite someone</p>
            <div className="flex flex-wrap gap-2">
              <Input
                type="email"
                required
                placeholder="name@company.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="min-w-0 flex-1"
                disabled={full}
              />
              <select
                aria-label="Role"
                className={selectClass + " h-9"}
                value={role}
                onChange={(e) => setRole(e.target.value as TeamRole)}
                disabled={full}
              >
                {ROLES.map((r) => (
                  <option key={r} value={r}>{roleLabel(r)}</option>
                ))}
              </select>
              <Button type="submit" size="sm" disabled={full || !email.trim() || invite.isPending}>
                <UserPlus className="mr-1.5 h-3.5 w-3.5" />
                {invite.isPending ? "Sending…" : "Send invite"}
              </Button>
            </div>
            <p className="text-xs text-muted-foreground">
              {roleLabel(role)}: {ROLE_HELP[role]}. Changing someone's role signs them out once.
            </p>
            {full && (
              <p className="text-xs text-muted-foreground">
                Your plan's seats are all used.{" "}
                <Link to="/settings" search={{ tab: "billing" }} className="font-medium text-foreground underline">
                  Upgrade
                </Link>{" "}
                to add more people.
              </p>
            )}
            {invite.isSuccess && !link && <p className="text-xs text-muted-foreground">Invite sent.</p>}
            {link && (
              <div className="flex items-center gap-2 rounded-lg border border-border p-2 text-xs">
                <span className="text-muted-foreground">No email was sent. Share this link (works once, 7 days):</span>
                {/* ph-no-capture: PostHog replay blanks this one-time link */}
                <code className="ph-no-capture min-w-0 flex-1 truncate">{link}</code>
                <button type="button" aria-label="Copy invite link" onClick={() => void navigator.clipboard.writeText(link)}>
                  <Copy className="h-3.5 w-3.5" />
                </button>
              </div>
            )}
          </form>
        )}

        {error && <p className="text-sm text-destructive">{errText(error)}</p>}
        {!admin && t && <p className="text-xs text-muted-foreground">Only admins can invite people or change roles.</p>}
      </CardContent>
    </Card>
  );
}
