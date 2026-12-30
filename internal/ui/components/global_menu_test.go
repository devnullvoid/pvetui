package components

import "testing"

func TestGlobalPluginShortcutReservesHostKeys(t *testing.T) {
	for _, test := range []struct {
		key, want rune
	}{
		{'d', 'd'}, {'p', 0}, {'?', 0}, {'i', 0}, {'q', 0}, {'A', 'A'}, {'h', 0}, {'j', 0}, {'k', 0}, {'l', 0}, {'x', 0},
	} {
		if got := globalPluginShortcut(test.key, []rune{'p', 'x'}); got != test.want {
			t.Errorf("shortcut %q = %q, want %q", test.key, got, test.want)
		}
	}
}
