package cli

import "testing"

func TestValidateDownMode(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		retain, remove, apply, deleteVolumes bool
		carrier                              int
		journal                              string
		wantError                            bool
	}{
		{"preview", false, false, false, false, 0, "", false},
		{"root only", false, false, true, false, 0, "", false},
		{"delete volumes", false, false, true, true, 0, "", false},
		{"retain", true, false, false, false, 2114, "journal", false},
		{"delete", false, true, false, false, 2114, "journal", false},
		{"combined", false, false, true, false, 2114, "journal", false},
		{"combined without journal", false, false, true, false, 2114, "", true},
		{"combined with retain", true, false, true, false, 2114, "journal", true},
		{"combined with delete", false, true, true, false, 2114, "journal", true},
		{"two staged flags", true, true, false, false, 2114, "journal", true},
		{"journal on preview", false, false, false, false, 0, "journal", true},
		{"delete volumes with carrier", false, false, true, true, 2114, "journal", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateDownMode(tc.retain, tc.remove, tc.apply, tc.deleteVolumes, tc.carrier, tc.journal); (err != nil) != tc.wantError {
				t.Fatalf("validateDownMode returned %v; want error: %v", err, tc.wantError)
			}
		})
	}
}
