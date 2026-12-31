package commands

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestPQAddressTypeHelp(t *testing.T) {
	for _, cmd := range []*cobra.Command{NewAccountCmd(), ImportKeyCmd(), PubKeyToAddrCmd(), SignRawTxCmd(), OneStepSendCmd()} {
		t.Run(cmd.Name(), func(t *testing.T) {
			require.Contains(t, cmd.UsageString(), "pq(5)")
		})
	}
}
