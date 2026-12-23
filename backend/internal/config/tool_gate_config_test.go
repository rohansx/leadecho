package config

import "testing"

func TestToolGateModeIsChecked(t *testing.T) {
	for _, tc := range []struct {
		url, mode string
		ok        bool
	}{{"", "", true}, {"", "typo", true}, {"http://gate", "watch", true}, {"http://gate", "enforce", true}, {"http://gate", "enforced", false}} {
		c := Config{Environment: "development", ToolGateURL: tc.url, ToolGateMode: tc.mode}
		if err := c.Validate(); (err == nil) != tc.ok {
			t.Errorf("url %q mode %q: err = %v", tc.url, tc.mode, err)
		}
	}
}
