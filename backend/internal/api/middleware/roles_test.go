package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"leadecho/internal/auth"
)

func TestViewerReadOnly(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := ViewerReadOnly(ok)
	cases := []struct {
		role, method string
		want         int
	}{
		{"viewer", http.MethodGet, 200},
		{"viewer", http.MethodPost, 403},
		{"viewer", http.MethodDelete, 403},
		{"editor", http.MethodPost, 200},
		{"admin", http.MethodPatch, 200},
		{"api_key", http.MethodPost, 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, "/x", nil)
		r = r.WithContext(WithClaims(r.Context(), &auth.Claims{Role: c.role}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.role, c.method, rec.Code, c.want)
		}
	}
}
