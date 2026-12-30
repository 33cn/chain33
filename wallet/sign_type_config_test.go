package wallet

import (
	"testing"

	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

// TestValidateWalletSignTypeRejectsAddressBoundDriver checks the wallet-wide default
// sign type cannot be leanSPHINCS: it only signs pq-v2 accounts, while the default
// account creation path uses address id 0.
func TestValidateWalletSignTypeRejectsAddressBoundDriver(t *testing.T) {
	require.Error(t, validateWalletSignType(int(types.PQCryptoID)))
	require.NoError(t, validateWalletSignType(types.SECP256K1))
}
