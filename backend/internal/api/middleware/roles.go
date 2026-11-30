package middleware

import "net/http"

// ViewerReadOnly lets viewers read but not change anything: any request
// other than GET/HEAD/OPTIONS from a viewer session gets 403.
func ViewerReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := ClaimsFromContext(r.Context()); c != nil && c.Role == "viewer" {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"error":"you have view-only access to this workspace"}`))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// AdminOnly limits a route to workspace admins (workspace-wide settings:
// AI keys, integrations, webhooks).
func AdminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := ClaimsFromContext(r.Context()); c == nil || c.Role != "admin" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":"only workspace admins can change this"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
