package cli

import "testing"

func TestValidateDownMode(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		retain, remove, apply bool
		journal               string
		wantError             bool
	}{
		{"preview", false, false, false, "", false},
		{"retain", true, false, false, "journal", false},
		{"delete", false, true, false, "journal", false},
		{"combined", false, false, true, "journal", false},
		{"combined without journal", false, false, true, "", true},
		{"combined with retain", true, false, true, "journal", true},
		{"combined with delete", false, true, true, "journal", true},
		{"two staged flags", true, true, false, "journal", true},
		{"journal on preview", false, false, false, "journal", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateDownMode(tc.retain, tc.remove, tc.apply, tc.journal); (err != nil) != tc.wantError {
				t.Fatalf("validateDownMode returned %v; want error: %v", err, tc.wantError)
			}
		})
	}
}
