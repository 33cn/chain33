package mempool

import (
	"errors"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/queue"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

// TestCheckTxUsesNextHeightForPayeeAddress checks the recipient address is validated at
// the height of the block the transaction would be packaged into, like the sender
// signature and the blocked-account check.
func TestCheckTxUsesNextHeightForPayeeAddress(t *testing.T) {
	address.Init(&address.Config{EnableHeight: map[string]int64{"pq": 100}})
	t.Cleanup(func() {
		address.Init(&address.Config{EnableHeight: map[string]int64{"pq": -1}})
	})
	q, mem := initEnv(1)
	defer q.Close()
	defer mem.Close()

	cfg := mem.client.GetConfig()
	pqTo := address.PubKeyToAddr(types.PQAddressID, make([]byte, 32))
	tx := createTx(cfg, privKey, pqTo, 1000)

	// At the tip the pq-v2 address driver is not enabled yet, but it is enabled in the
	// next block, so the transaction must enter the mempool.
	mem.setHeader(&types.Header{Height: 99, BlockTime: 1})
	msg := mem.checkTx(&queue.Message{Data: tx})
	require.Same(t, tx, msg.Data, "pq-v2 payee must be accepted for the next block")

	// The block after the enable height no longer accepts the old activation state only:
	// at height 98 the next block is 99, where pq-v2 is still disabled.
	mem.setHeader(&types.Header{Height: 98, BlockTime: 1})
	msg = mem.checkTx(&queue.Message{Data: tx})
	err, ok := msg.Data.(error)
	require.True(t, ok)
	require.True(t, errors.Is(err, types.ErrInvalidAddress))
}
