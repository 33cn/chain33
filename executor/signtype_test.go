package executor

import (
	"errors"
	"testing"

	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	"github.com/stretchr/testify/require"
)

// TestCheckTxRejectsInvalidSignAddress covers a crafted Ty reaching execution from a
// block instead of the mempool: checkTx must reject it before any code reads From().
func TestCheckTxRejectsInvalidSignAddress(t *testing.T) {
	execute, cfg := newBlockedExecutor(t, nil)
	to, _ := util.Genaddress()
	tx := util.CreateCoinsTx(cfg, util.TestPrivkeyList[0], to, 1000)
	require.True(t, tx.CheckSign(1))

	tx.Signature.Ty = types.EncodeSignID(types.SECP256K1, 4)
	require.True(t, tx.CheckSign(1), "the signature does not cover Ty")
	err := execute.checkTx(tx, 0)
	require.Error(t, err)
	require.True(t, errors.Is(err, types.ErrSign))
}
