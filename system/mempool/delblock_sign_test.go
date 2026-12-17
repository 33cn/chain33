package mempool

import (
	"testing"

	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sendDelBlock(t *testing.T, mem *Mempool, block *types.Block) {
	t.Helper()
	mem.setHeader(&types.Header{Height: block.Height, BlockTime: block.BlockTime + 1})
	msg := mem.client.NewMessage("mempool", types.EventDelBlock, &types.BlockDetail{Block: block})
	require.NoError(t, mem.client.Send(msg, true))
	// EventDelBlock 没有回包，用一次同步请求确认它已在事件循环中处理完
	sizeMsg := mem.client.NewMessage("mempool", types.EventGetMempoolSize, nil)
	require.NoError(t, mem.client.Send(sizeMsg, true))
	_, err := mem.client.Wait(sizeMsg)
	require.NoError(t, err)
}

func mempoolAllTxs(t *testing.T, mem *Mempool) []*types.Transaction {
	t.Helper()
	msg := mem.client.NewMessage("mempool", types.EventGetMempool, &types.ReqGetMempool{IsAll: true})
	require.NoError(t, mem.client.Send(msg, true))
	reply, err := mem.client.Wait(msg)
	require.NoError(t, err)
	return reply.GetData().(*types.ReplyTxList).GetTxs()
}

func corruptSignature(tx *types.Transaction) *types.Transaction {
	forged := types.CloneTx(tx)
	forged.Signature = &types.Signature{
		Ty:        tx.Signature.Ty,
		Pubkey:    append([]byte(nil), tx.Signature.Pubkey...),
		Signature: append([]byte(nil), tx.Signature.Signature...),
	}
	forged.Signature.Signature[0] ^= 0xff
	return forged
}

// TestDelBlockSkipsInvalidSignedTx checks that transactions returned to the pool after a
// rollback must carry a valid signature; otherwise PreExecBlock's fast path would trust
// a transaction that never passed signature verification.
func TestDelBlockSkipsInvalidSignedTx(t *testing.T) {
	q, mem := initEnv(0)
	defer q.Close()
	defer mem.Close()
	cfg := q.GetConfig()

	valid := createTx(cfg, mainPriv, toAddr, 1)
	forged := corruptSignature(createTx(cfg, mainPriv, toAddr, 2))
	require.True(t, valid.CheckSign(2))
	require.False(t, forged.CheckSign(2))

	block := &types.Block{Height: 2, BlockTime: 1e9, Txs: []*types.Transaction{valid, forged}}
	sendDelBlock(t, mem, block)

	txs := mempoolAllTxs(t, mem)
	require.Len(t, txs, 1)
	assert.Equal(t, valid.Hash(), txs[0].Hash())
}

// TestDelBlockVerifiesEveryGroupMember checks that a rolled-back transaction group is
// verified member by member, not just through the packed carrier's head signature.
func TestDelBlockVerifiesEveryGroupMember(t *testing.T) {
	newGroup := func(cfg *types.Chain33Config, corruptSecond bool) []*types.Transaction {
		memberA := &types.Transaction{Execer: []byte("coins"), Payload: types.Encode(transfer), Expire: 0, To: toAddr}
		memberB := &types.Transaction{Execer: []byte("coins"), Payload: types.Encode(transfer), Expire: 0, To: toAddr}
		memberA.Nonce = random.Int63()
		memberB.Nonce = random.Int63()
		group, err := types.CreateTxGroup([]*types.Transaction{memberA, memberB}, cfg.GetMinTxFeeRate())
		require.Nil(t, err)
		require.Nil(t, group.SignN(0, types.SECP256K1, mainPriv))
		require.Nil(t, group.SignN(1, types.SECP256K1, mainPriv))
		if corruptSecond {
			group.Txs[1].Signature.Signature[0] ^= 0xff
		}
		return []*types.Transaction{group.Txs[0], group.Txs[1]}
	}

	t.Run("valid group enters pool", func(t *testing.T) {
		q, mem := initEnv(0)
		defer q.Close()
		defer mem.Close()
		txs := newGroup(q.GetConfig(), false)
		block := &types.Block{Height: 2, BlockTime: 1e9, Txs: txs}
		sendDelBlock(t, mem, block)
		assert.Equal(t, 1, len(mempoolAllTxs(t, mem)))
	})

	t.Run("group with invalid member skipped", func(t *testing.T) {
		q, mem := initEnv(0)
		defer q.Close()
		defer mem.Close()
		txs := newGroup(q.GetConfig(), true)
		block := &types.Block{Height: 2, BlockTime: 1e9, Txs: txs}
		sendDelBlock(t, mem, block)
		assert.Empty(t, mempoolAllTxs(t, mem))
	})
}
