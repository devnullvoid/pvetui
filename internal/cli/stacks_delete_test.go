package cli

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadRetentionCompletion(t *testing.T) {
	header := "{\"version\":2,\"state\":\"planned\"}\n"
	pending := "{\"state\":\"transfer-pending\",\"vmid\":2107}\n"
	retained := "{\"state\":\"retained\",\"vmid\":2107,\"retained_volume\":\"local-lvm:vm-2114-disk-1\"}\n"
	complete := "{\"state\":\"complete\",\"seal\":{\"carrier_digest\":\"digest\"}}\n"
	_, events, seal, err := readRetentionCompletion(strings.NewReader(header + pending + retained + complete))
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, "digest", seal.CarrierDigest)
	for _, input := range []string{
		header + pending + complete,
		header + retained + complete,
		header + pending + retained,
		header + complete + "{}",
		strings.Replace(header, "2", "1", 1) + complete,
	} {
		_, _, _, err := readRetentionCompletion(strings.NewReader(input))
		require.Error(t, err)
	}
}
