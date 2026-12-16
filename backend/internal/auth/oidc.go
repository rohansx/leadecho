package auth

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

// NewOIDCProvider signs in through any OpenID Connect issuer (Keycloak realm,
// Logto, ...). Endpoints come from the issuer's discovery document, fetched on
// first use and retried until it succeeds, so the API boots even if the
// identity server is down.
//
// issuer examples: https://auth.leadecho.app/realms/leadecho, https://auth.example.com/oidc
//
// idps lists the Keycloak identity providers (e.g. "google", "github") that
// ?idp=<alias> may jump straight to via kc_idp_hint; anything else is ignored.
func NewOIDCProvider(issuer, clientID, secret, redirectURL string, idps []string) *Provider {
	p := &Provider{Name: "oidc", oauth: &oauth2.Config{
		ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURL,
		Scopes: []string{"openid", "email", "profile"},
	}}
	d := &oidcDiscovery{issuer: strings.TrimRight(issuer, "/"), client: &http.Client{Timeout: 10 * time.Second}}
	p.prepare = func(ctx context.Context) error { return d.load(ctx, p) }
	p.fetch = func(ctx context.Context, c *http.Client) (identity, error) { return fetchOIDCUser(ctx, c, p.apiURL) }
	hint := func(r *http.Request) string {
		if idp := r.URL.Query().Get("idp"); slices.Contains(idps, idp) {
			return idp
		}
		return ""
	}
	p.authOpts = func(r *http.Request) []oauth2.AuthCodeOption {
		// Straight to Google/GitHub: the provider's own screen signs up and in alike.
		if idp := hint(r); idp != "" {
			return []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("kc_idp_hint", idp)}
		}
		return d.registerOpts(r)
	}
	p.authURL = func(r *http.Request, u string) string {
		if hint(r) != "" {
			return u
		}
		return d.registerURL(r, u)
	}
	return p
}

type oidcDiscovery struct {
	issuer string
	client *http.Client

	mu       sync.Mutex
	done     bool
	auth     string // authorization endpoint
	register string // Keycloak's sign-up endpoint, "" for other issuers
}

func (d *oidcDiscovery) load(ctx context.Context, p *Provider) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done {
		return nil
	}
	var doc struct {
		Issuer        string `json:"issuer"`
		Authorization string `json:"authorization_endpoint"`
		Token         string `json:"token_endpoint"`
		UserInfo      string `json:"userinfo_endpoint"`
		EndSession    string `json:"end_session_endpoint"`
	}
	if err := getJSON(ctx, d.client, d.issuer+"/.well-known/openid-configuration", &doc); err != nil {
		return fmt.Errorf("oidc discovery: %w", err)
	}
	if strings.TrimRight(doc.Issuer, "/") != d.issuer {
		return fmt.Errorf("oidc discovery: issuer %q does not match configured %q", doc.Issuer, d.issuer)
	}
	if doc.Authorization == "" || doc.Token == "" || doc.UserInfo == "" {
		return fmt.Errorf("oidc discovery: missing endpoints")
	}
	p.oauth.Endpoint = oauth2.Endpoint{AuthURL: doc.Authorization, TokenURL: doc.Token}
	p.apiURL = doc.UserInfo
	p.endSession = doc.EndSession
	d.auth = doc.Authorization
	if base, ok := strings.CutSuffix(doc.Authorization, "/protocol/openid-connect/auth"); ok {
		d.register = base + "/protocol/openid-connect/registrations"
	}
	d.done = true
	return nil
}

// registerOpts opens Logto's sign-up screen for ?screen=register. Keycloak
// takes a different URL instead, see registerURL.
func (d *oidcDiscovery) registerOpts(r *http.Request) []oauth2.AuthCodeOption {
	d.mu.Lock()
	defer d.mu.Unlock()
	if r.URL.Query().Get("screen") != "register" || d.register != "" {
		return nil
	}
	return []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("first_screen", "register")}
}

// registerURL points ?screen=register at Keycloak's sign-up endpoint.
// Not prompt=create: Keycloak forwards the client's prompt to the social
// provider, and Google answers "Error 400: invalid_request" to prompt=create.
// ponytail: the registrations endpoint is deprecated in Keycloak 26 but works;
// if it is removed, set a fixed prompt on each identity provider and return to prompt=create.
func (d *oidcDiscovery) registerURL(r *http.Request, u string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if r.URL.Query().Get("screen") != "register" || d.register == "" {
		return u
	}
	return d.register + strings.TrimPrefix(u, d.auth)
}

func fetchOIDCUser(ctx context.Context, c *http.Client, userinfoURL string) (identity, error) {
	var u struct {
		Sub               string `json:"sub"`
		Email             string `json:"email"`
		EmailVerified     bool   `json:"email_verified"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
		Username          string `json:"username"`
		Picture           string `json:"picture"`
	}
	if err := getJSON(ctx, c, userinfoURL, &u); err != nil {
		return identity{}, err
	}
	name := u.Name
	for _, alt := range []string{u.PreferredUsername, u.Username} {
		if name == "" {
			name = alt
		}
	}
	return identity{ID: u.Sub, Email: u.Email, EmailVerified: u.EmailVerified, Name: name, Avatar: u.Picture}, nil
}
