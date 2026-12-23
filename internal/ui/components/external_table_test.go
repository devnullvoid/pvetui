package components

import (
	"slices"
	"testing"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func TestExternalTableOrderKeepsOriginalRowIndexes(t *testing.T) {
	rows := [][]string{{"10", "Web"}, {"2", "Web proxy"}, {"1", "DB"}}
	for _, test := range []struct {
		desc bool
		want []int
	}{
		{false, []int{1, 0}},
		{true, []int{0, 1}},
	} {
		if got := externalTableOrder(rows, "WEB", 0, test.desc, nil); !slices.Equal(got, test.want) {
			t.Fatalf("got row indexes %v, want %v", got, test.want)
		}
	}
}

func TestExternalTableTogglePreservesGuestRowIndex(t *testing.T) {
	rows := [][]string{{"10", "stopped"}, {"2", "running"}, {"1", "running"}}
	toggle := &extensions.TableToggle{Column: 1, Value: "running"}
	if got := externalTableOrder(rows, "runn", 0, false, toggle); !slices.Equal(got, []int{2, 1}) {
		t.Fatalf("unexpected filtered rows: %v", got)
	}
}
