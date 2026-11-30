package auth

import (
	"bytes"
	"context"
	"html/template"
	"strings"
)

// mailer sends transactional email through Resend. With no API key it is
// disabled and every send is a no-op (callers decide what that means).
type mailer struct {
	apiKey      string
	frontendURL string
	from        string
}

func (m mailer) enabled() bool { return m.apiKey != "" }

// resendEndpointOverride points auth mail at a test server ("" = Resend).
var resendEndpointOverride = ""

// email is one transactional message. Every field is plain text; the
// template escapes it.
type email struct {
	Subject   string
	Preheader string // inbox preview line
	Heading   string
	Lines     []string    // paragraphs
	Details   [][2]string // label/value rows in a box (optional)
	Button    string
	Link      string
	Note      string // small print under the button, e.g. expiry
	Reason    string // footer: why they got this
}

func (m mailer) send(ctx context.Context, to string, e email) error {
	html, text, err := e.render()
	if err != nil {
		return err
	}
	return Resend{APIKey: m.apiKey, From: m.from, Endpoint: resendEndpointOverride}.SendText(ctx, []string{to}, e.Subject, html, text)
}

// Table layout and inline styles: what Gmail, Outlook and Apple Mail all render.
var emailHTML = template.Must(template.New("email").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light"><meta name="supported-color-schemes" content="light"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:0;background:#f5f5f4;-webkit-text-size-adjust:100%">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;color:#f5f5f4">{{.Preheader}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f5f5f4">
<tr><td align="center" style="padding:40px 16px">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:520px">
    <tr><td style="padding:0 4px 20px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;font-size:17px;font-weight:700;color:#0c0a09;letter-spacing:-0.01em">
      <span style="color:#f0b429;font-size:20px;line-height:1">&#9679;</span>&nbsp;LeadEcho
    </td></tr>
    <tr><td style="background:#ffffff;border:1px solid #e7e5e4;border-radius:12px;padding:36px 32px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#0c0a09">
      <h1 style="margin:0 0 16px;font-size:22px;line-height:1.3;font-weight:700;letter-spacing:-0.01em">{{.Heading}}</h1>
      {{range .Lines}}<p style="margin:0 0 14px;font-size:15px;line-height:1.6;color:#44403c">{{.}}</p>{{end}}
      {{if .Details}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:8px 0 18px;background:#fafaf9;border:1px solid #e7e5e4;border-radius:8px">
        {{range .Details}}<tr><td style="padding:10px 14px;font-size:13px;color:#78716c;width:96px">{{index . 0}}</td><td style="padding:10px 14px;font-size:14px;color:#0c0a09;font-weight:600">{{index . 1}}</td></tr>{{end}}
      </table>{{end}}
      <table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:22px 0 6px"><tr>
        <td style="border-radius:8px;background:#0c0a09"><a href="{{.Link}}" style="display:inline-block;padding:13px 26px;font-size:15px;font-weight:600;color:#ffffff;text-decoration:none;border-radius:8px">{{.Button}}</a></td>
      </tr></table>
      {{if .Note}}<p style="margin:14px 0 0;font-size:13px;line-height:1.5;color:#78716c">{{.Note}}</p>{{end}}
      <p style="margin:22px 0 0;padding-top:18px;border-top:1px solid #f0efed;font-size:12px;line-height:1.5;color:#a8a29e">Button not working? Paste this link into your browser:<br><a href="{{.Link}}" style="color:#a16207;word-break:break-all">{{.Link}}</a></p>
    </td></tr>
    <tr><td style="padding:20px 4px 0;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;font-size:12px;line-height:1.5;color:#a8a29e">
      {{.Reason}}<br>LeadEcho &middot; <a href="https://leadecho.app" style="color:#a8a29e">leadecho.app</a>
    </td></tr>
  </table>
</td></tr></table>
</body></html>`))

func (e email) render() (html, text string, err error) {
	var b bytes.Buffer
	if err := emailHTML.Execute(&b, e); err != nil {
		return "", "", err
	}
	var t strings.Builder
	t.WriteString(e.Heading + "\n\n")
	for _, l := range e.Lines {
		t.WriteString(l + "\n\n")
	}
	for _, d := range e.Details {
		t.WriteString(d[0] + ": " + d[1] + "\n")
	}
	if len(e.Details) > 0 {
		t.WriteString("\n")
	}
	t.WriteString(e.Button + ": " + e.Link + "\n")
	if e.Note != "" {
		t.WriteString("\n" + e.Note + "\n")
	}
	t.WriteString("\n--\n" + e.Reason + "\nLeadEcho · https://leadecho.app\n")
	return b.String(), t.String(), nil
}

const ignoreIfNotYou = "You got this because someone used this address on LeadEcho. If it wasn't you, ignore it."

func (m mailer) welcome(ctx context.Context, name, to string) error {
	return m.send(ctx, to, email{
		Subject:   "Welcome to LeadEcho",
		Preheader: "Three steps to your first lead.",
		Heading:   "Welcome, " + name,
		Lines: []string{
			"LeadEcho finds people asking for what you sell on Reddit, Hacker News, X and LinkedIn, and helps you reply.",
			"To get your first leads: add a few keywords, describe the problem you solve, and check your inbox. New matches arrive on their own.",
		},
		Button: "Open LeadEcho",
		Link:   m.frontendURL + "/inbox",
		Reason: "You got this because you created a LeadEcho account.",
	})
}

func (m mailer) verify(ctx context.Context, to, rawToken string) error {
	return m.send(ctx, to, email{
		Subject:   "Confirm your email for LeadEcho",
		Preheader: "One click to finish creating your account.",
		Heading:   "Confirm your email",
		Lines:     []string{"Confirm this address to finish creating your LeadEcho account."},
		Button:    "Confirm email",
		Link:      m.frontendURL + "/api/v1/auth/verify?token=" + rawToken,
		Note:      "The link expires in 24 hours.",
		Reason:    ignoreIfNotYou,
	})
}

func (m mailer) reset(ctx context.Context, to, rawToken string) error {
	return m.send(ctx, to, email{
		Subject:   "Reset your LeadEcho password",
		Preheader: "Choose a new password. The link works once.",
		Heading:   "Reset your password",
		Lines:     []string{"Someone asked to reset the password for this LeadEcho account. Choose a new one below."},
		Button:    "Choose a new password",
		Link:      m.frontendURL + "/reset-password?token=" + rawToken,
		Note:      "The link expires in 1 hour and works once. If you didn't ask for this, your password stays as it is.",
		Reason:    ignoreIfNotYou,
	})
}

var roleLabels = map[string]string{
	"admin":  "Admin: everything, including team and billing",
	"editor": "Editor: leads, replies and keywords",
	"viewer": "Viewer: read-only",
}

func (m mailer) invite(ctx context.Context, to, inviter, workspace, role, link string) error {
	if r := []rune(workspace); len(r) > 60 {
		workspace = string(r[:60]) + "…"
	}
	who := "You've been"
	if inviter != "" {
		who = inviter + " has"
	}
	label := roleLabels[role]
	if label == "" {
		label = role
	}
	return m.send(ctx, to, email{
		Subject:   "Join " + workspace + " on LeadEcho",
		Preheader: who + " invited you to " + workspace + ".",
		Heading:   "Join " + workspace + " on LeadEcho",
		Lines:     []string{who + " invited you to find and reply to leads together in LeadEcho."},
		Details:   [][2]string{{"Workspace", workspace}, {"Your role", label}, {"Email", to}},
		Button:    "Accept invite",
		Link:      link,
		Note:      "Takes a few seconds: choose a password and you're in. The link expires in 7 days and works once.",
		Reason:    "You got this because someone invited " + to + " to their LeadEcho workspace. Not expecting it? Ignore this email.",
	})
}
