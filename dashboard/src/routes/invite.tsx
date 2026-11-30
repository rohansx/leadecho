// invite: the page a team invite email links to (/invite?token=...). The
// invitee sets a name and password here (the emailed token proves the
// address), or signs in with SSO/Google through /auth/invite/start, which
// carries the token through sign-in; it joins when the email matches.
import { createFileRoute } from "@tanstack/react-router";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Logo } from "@/components/marketing/logo";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { FormError, GitHubIcon, GoogleIcon } from "@/components/auth/auth-shared";
import { errorMessage } from "@/components/auth/errors";
import { getAuthProviders } from "@/lib/api";
import { ROLE_HELP, acceptInvite, getInvite } from "@/lib/team-api";

export const Route = createFileRoute("/invite")({
  validateSearch: (s: Record<string, unknown>) => ({ token: typeof s.token === "string" ? s.token : "" }),
  component: InvitePage,
});

// startURL hands off to a sign-in provider with the invite token kept for the callback.
const startURL = (token: string, via: "oidc" | "google" | "github") =>
  `/api/v1/auth/invite/start?token=${encodeURIComponent(token)}&via=${via}`;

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
      window.location.assign("/inbox"); // full load so the session is picked up
    } catch (err: unknown) {
      setError(errorMessage(err));
      setSaving(false);
    }
  };

  const inv = invite.data;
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
                  {inv.invited_by ? `${inv.invited_by} invited you` : "You're invited"} as {inv.role} ({ROLE_HELP[inv.role].toLowerCase()}).
                  You'll sign in as {inv.email}.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                {providers.data?.oidc ? (
                  <Button asChild className="w-full" size="lg">
                    <a href={startURL(token, "oidc")}>Continue as {inv.email}</a>
                  </Button>
                ) : (
                  <>
                    <form onSubmit={submit} className="space-y-3">
                      <Input placeholder="Your name" value={name} onChange={(e) => setName(e.target.value)} required autoComplete="name" />
                      <Input
                        type="password"
                        placeholder="Password (min 8 characters)"
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        required
                        minLength={8}
                        maxLength={72}
                        autoComplete="new-password"
                      />
                      <FormError message={error} />
                      <Button type="submit" className="w-full" size="lg" disabled={saving}>
                        {saving ? "Joining…" : "Join workspace"}
                      </Button>
                    </form>
                    {providers.data?.google && (
                      <Button asChild className="w-full" size="lg" variant="outline">
                        <a href={startURL(token, "google")}>
                          <GoogleIcon />
                          Continue with Google
                        </a>
                      </Button>
                    )}
                    {providers.data?.github && (
                      <Button asChild className="w-full" size="lg" variant="outline">
                        <a href={startURL(token, "github")}>
                          <GitHubIcon />
                          Continue with GitHub
                        </a>
                      </Button>
                    )}
                  </>
                )}
                {providers.data?.oidc && (
                  <p className="text-xs text-muted-foreground">
                    Use {inv.email} when you sign up or sign in with Google. A different address gets its own workspace instead.
                  </p>
                )}
              </CardContent>
            </>
          )}
        </Card>
      </div>
    </div>
  );
}
