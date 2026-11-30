package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	goredis "github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"leadecho/internal/auth"
	"leadecho/internal/config"
	"leadecho/internal/database"
	"leadecho/internal/kcadmin"
	"leadecho/internal/lobby"
)

// registerAuthRoutes mounts built-in auth: email/password (with verification
// and reset), and Google/GitHub OAuth when their credentials are configured.
// It returns the session-version checker the protected-route middleware uses
// and the email handler (team invites send mail through it).
func registerAuthRoutes(r chi.Router, cfg *config.Config, q *database.Queries, redis *goredis.Client, onSignup func(context.Context, string) error, logger zerolog.Logger) (*auth.SessionVersions, *auth.EmailHandler) {
	versions := auth.NewSessionVersions(q)
	var counter auth.Counter
	if redis != nil {
		counter = auth.NewRedisCounter(redis)
	}
	email := auth.NewEmailHandler(auth.Config{
		JWTSecret:           cfg.JWTSecret,
		FrontendURL:         cfg.FrontendURL,
		ResendAPIKey:        cfg.ResendAPIKey,
		RequireVerification: cfg.RequireEmailVerification(),
		SecureCookie:        cfg.SecureCookies(),
		TrustedProxyHops:    cfg.TrustedProxyHops,
		FromEmail:           cfg.DigestFromEmail, // one verified sender for all mail
	}, q, counter, versions, logger)
	email.OnSignup = onSignup
	if !email.RequiresVerification() {
		logger.Warn().Msg("RESEND_API_KEY not set: email verification and password-reset emails are disabled; new password accounts are auto-verified")
	}

	r.Post("/auth/register", email.Register)
	r.Post("/auth/login", email.Login)
	r.Post("/auth/logout", email.Logout)
	r.Get("/auth/me", email.Me)
	r.Get("/auth/verify", email.Verify)
	r.Post("/auth/resend-verification", email.ResendVerification)
	r.Post("/auth/forgot-password", email.ForgotPassword)
	r.Post("/auth/reset-password", email.ResetPassword)
	r.Get("/auth/invite", email.InviteInfo)
	if kc := kcadmin.New(cfg.OIDCIssuer, cfg.KeycloakAdminURL, cfg.OIDCClientID, cfg.OIDCClientSecret); kc != nil {
		email.SetInviteLogins(kc) // invitees pick a password that becomes their Keycloak login
	}
	r.Post("/auth/invite/accept", email.AcceptInvite)
	r.Get("/auth/invite/start", email.StartInvite)
	// Lobby claimable accounts: this GET is the waitlist's Invite URL.
	if l := lobby.New(cfg.LobbyURL, cfg.LobbySecretKey); l != nil {
		var idp auth.IdPUsers
		if kc := kcadmin.New(cfg.OIDCIssuer, cfg.KeycloakAdminURL, cfg.OIDCClientID, cfg.OIDCClientSecret); kc != nil {
			idp = kc
		}
		claim := auth.NewClaimHandler(email, l, idp)
		r.Get("/auth/claim", claim.Redeem)
		r.Post("/auth/claim/password", claim.SetPassword)
	}

	front := strings.TrimRight(cfg.FrontendURL, "/")
	redirect := func(set, provider string) string {
		if set != "" {
			return set
		}
		return front + "/api/v1/auth/" + provider + "/callback"
	}
	var google, github, oidc bool
	idps := []string{}
	if cfg.OIDCIssuer != "" && cfg.OIDCClientID != "" && cfg.OIDCClientSecret != "" {
		for _, s := range strings.Split(cfg.OIDCIdPs, ",") {
			if s = strings.TrimSpace(s); s != "" {
				idps = append(idps, s)
			}
		}
		h := auth.NewOAuthHandler(auth.NewOIDCProvider(cfg.OIDCIssuer, cfg.OIDCClientID, cfg.OIDCClientSecret, redirect(cfg.OIDCRedirectURL, "oidc"), idps), email)
		r.Get("/auth/oidc", h.Login)
		r.Get("/auth/oidc/callback", h.Callback)
		r.Get("/auth/oidc/logout", h.Logout)
		oidc = true
	}
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		h := auth.NewOAuthHandler(auth.NewGoogleProvider(cfg.GoogleClientID, cfg.GoogleClientSecret, redirect(cfg.GoogleRedirectURL, "google")), email)
		r.Get("/auth/google", h.Login)
		r.Get("/auth/google/callback", h.Callback)
		google = true
	}
	if cfg.GitHubClientID != "" && cfg.GitHubClientSecret != "" {
		h := auth.NewOAuthHandler(auth.NewGitHubProvider(cfg.GitHubClientID, cfg.GitHubClientSecret, redirect(cfg.GitHubRedirectURL, "github")), email)
		r.Get("/auth/github", h.Login)
		r.Get("/auth/github/callback", h.Callback)
		github = true
	}

	idpJSON, _ := json.Marshal(idps)
	providers := fmt.Sprintf(`{"google":%t,"github":%t,"oidc":%t,"oidc_idps":%s,"password":true,"email_verification":%t}`, google, github, oidc, idpJSON, email.RequiresVerification())
	r.Get("/auth/providers", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(providers))
	})
	return versions, email
}
