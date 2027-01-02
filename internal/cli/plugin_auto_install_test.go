package cli

import "testing"

func TestShouldSkipAutoInstall(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		skip bool
	}{
		{[]string{"nodes", "list"}, false},
		{[]string{"plugin", "run", "demo", "show"}, false},
		{[]string{"--version"}, true},
		{[]string{"--help"}, true},
		{[]string{"plugin", "install", "demo"}, true},
		{[]string{"plugin", "remove", "demo"}, true},
		{[]string{"completion", "fish"}, true},
		{[]string{"__complete", "pl"}, true},
	} {
		if got := shouldSkipAutoInstall(tc.args); got != tc.skip {
			t.Errorf("shouldSkipAutoInstall(%v) = %v, want %v", tc.args, got, tc.skip)
		}
	}
}
