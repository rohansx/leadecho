package reply

import "testing"

func TestWantsTrackedLink(t *testing.T) {
	const dest = "https://www.cloakpipe.co/pricing"
	tests := []struct {
		name    string
		dest    string
		linksOn bool
		want    bool
	}{
		{"links on", dest, true, true},
		{"links on, no destination", "", true, false},
		{"links off: the draft keeps the customer's own link", dest, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wantsTrackedLink(tt.dest, tt.linksOn); got != tt.want {
				t.Fatalf("wantsTrackedLink = %v, want %v", got, tt.want)
			}
		})
	}
}
