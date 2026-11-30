// invite: the page a team invite email links to (/invite?token=...). One
// step, like Slack or Linear: the invited email is filled in, the invitee
// types a name and password and is in. With Keycloak that password becomes
// their (already verified) login for next time. Or they continue with a
// social sign-in through /auth/invite/start, which carries the token through
// sign-in and joins when the email matches.
import { createFileRoute } from "@tanstack/react-router";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Logo } from "@/components/marketing/logo";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { FormError, GitHubIcon, GoogleIcon } from "@/components/auth/auth-shared";
import { errorMessage } from "@/components/auth/errors";
import { getAuthProviders, type AuthProviders } from "@/lib/api";
import { ROLE_HELP, acceptInvite, getInvite } from "@/lib/team-api";

export const Route = createFileRoute("/invite")({
  validateSearch: (s: Record<string, unknown>) => ({ token: typeof s.token === "string" ? s.token : "" }),
  component: InvitePage,
});

type Social = { key: string; label: string; icon?: React.ReactNode; href: (token: string) => string };

const start = (token: string, via: string, idp?: string) =>
  `/api/v1/auth/invite/start?token=${encodeURIComponent(token)}&via=${via}${idp ? `&idp=${idp}` : ""}`;

// The one-click sign-ins this instance offers: Keycloak's brokered IdPs, or
// the built-in Google/GitHub providers on instances without Keycloak.
function socials(p: AuthProviders | undefined): Social[] {
  if (!p) return [];
  const icons: Record<string, React.ReactNode> = { google: <GoogleIcon />, github: <GitHubIcon /> };
  const label = (k: string) => (k === "github" ? "GitHub" : k === "linkedin" ? "LinkedIn" : k[0].toUpperCase() + k.slice(1));
  if (p.oidc) {
    return (p.oidc_idps ?? []).map((k) => ({ key: k, label: label(k), icon: icons[k], href: (t) => start(t, "oidc", k) }));
  }
  return (["google", "github"] as const)
    .filter((k) => p[k])
    .map((k) => ({ key: k, label: label(k), icon: icons[k], href: (t) => start(t, k) }));
}

function InvitePage() {
  const { token } = Route.useSearch();
  const invite = useQuery({ queryKey: ["invite", token], queryFn: () => getInvite(token), enabled: !!token, retry: false });
  const providers = useQuery({ queryKey: ["auth-providers"], queryFn: getAuthProviders, staleTime: Infinity });
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSaving(true);
    try {
      await acceptInvite(token, name, password);
      window.location.assign("/inbox"); // full load so the new session is picked up
    } catch (err: unknown) {
      setError(errorMessage(err));
      setSaving(false);
    }
  };

  const inv = invite.data;
  const social = socials(providers.data);
  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <div className="w-full max-w-md">
        <div className="mb-8 flex justify-center">
          <Logo className="text-2xl [&>svg]:size-8" />
        </div>
        <Card className="w-full">
          {!token || invite.isError ? (
            <CardHeader>
              <CardTitle>This invite doesn't work</CardTitle>
              <CardDescription>
                It may have expired, been cancelled or already been used. Ask the person who invited you to send a new one.
              </CardDescription>
            </CardHeader>
          ) : !inv ? (
            <CardHeader>
              <CardDescription>Loading invite…</CardDescription>
            </CardHeader>
          ) : (
            <>
              <CardHeader>
                <CardTitle>Join {inv.workspace_name}</CardTitle>
                <CardDescription>
                  {inv.invited_by ? `${inv.invited_by} invited you` : "You're invited"} as {inv.role}:{" "}
                  {ROLE_HELP[inv.role].toLowerCase()}.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <form onSubmit={submit} className="space-y-3">
                  <Input value={inv.email} readOnly disabled aria-label="Email" />
                  <Input placeholder="Your name" value={name} onChange={(e) => setName(e.target.value)} required autoComplete="name" autoFocus />
                  <Input
                    type="password"
                    placeholder="Choose a password (min 8 characters)"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                    minLength={8}
                    maxLength={72}
                    autoComplete="new-password"
                  />
                  <FormError message={error} />
                  <Button type="submit" className="w-full" size="lg" disabled={saving}>
                    {saving ? "Joining…" : `Join ${inv.workspace_name}`}
                  </Button>
                </form>
                {social.length > 0 && (
                  <>
                    <div className="relative">
                      <div className="absolute inset-0 flex items-center">
                        <span className="w-full border-t border-border" />
                      </div>
                      <div className="relative flex justify-center text-xs">
                        <span className="bg-card px-2 text-muted-foreground">or join with</span>
                      </div>
                    </div>
                    <div className="grid gap-2" style={{ gridTemplateColumns: `repeat(${Math.min(social.length, 3)}, minmax(0, 1fr))` }}>
                      {social.map((s) => (
                        <Button key={s.key} asChild variant="outline" size="lg">
                          <a href={s.href(token)}>
                            {s.icon}
                            {s.label}
                          </a>
                        </Button>
                      ))}
                    </div>
                    <p className="text-center text-xs text-muted-foreground">Use your {inv.email} account there.</p>
                  </>
                )}
              </CardContent>
            </>
          )}
        </Card>
      </div>
    </div>
  );
}
