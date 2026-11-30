package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every auth email renders, escapes what users control (names, workspace
// names), carries its link in the button and as text, and sends a plain-text
// part. EMAIL_PREVIEW_DIR=dir writes each email's HTML there to look at.
func TestEmailsRender(t *testing.T) {
	var sent []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		sent = append(sent, body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	m := mailer{apiKey: "re_test", frontendURL: "https://leadecho.app", from: "LeadEcho <hello@leadecho.io>"}
	ctx := context.Background()

	// Point the mailer's Resend at the test server.
	orig := resendEndpointOverride
	resendEndpointOverride = srv.URL
	defer func() { resendEndpointOverride = orig }()

	evil := `<script>alert(1)</script> & Co`
	for name, send := range map[string]func() error{
		"welcome": func() error { return m.welcome(ctx, evil, "a@t.test") },
		"verify":  func() error { return m.verify(ctx, "a@t.test", "tok123") },
		"reset":   func() error { return m.reset(ctx, "a@t.test", "tok123") },
		"invite": func() error {
			return m.invite(ctx, "a@t.test", "Olive Owner", evil, "editor", "https://leadecho.app/invite?token=tok123")
		},
	} {
		sent = nil
		if err := send(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(sent) != 1 {
			t.Fatalf("%s: %d sends", name, len(sent))
		}
		html, _ := sent[0]["html"].(string)
		text, _ := sent[0]["text"].(string)
		if strings.Contains(html, "<script>") {
			t.Errorf("%s: unescaped user input in HTML", name)
		}
		if name == "invite" && !strings.Contains(html, "Editor: leads, replies and keywords") {
			t.Error("invite: role details missing")
		}
		if !strings.Contains(html, "https://leadecho.app/") || text == "" || !strings.Contains(text, "https://leadecho.app/") {
			t.Errorf("%s: link missing from HTML or text part", name)
		}
		if dir := os.Getenv("EMAIL_PREVIEW_DIR"); dir != "" {
			os.WriteFile(filepath.Join(dir, name+".html"), []byte(html), 0o644)
		}
	}
}
