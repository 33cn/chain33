// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package util

import (
	"strings"
	"testing"

	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/queue"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// mempoolTxListClient 按交易哈希返回 mempool 中保存的已签名交易。
type mempoolTxListClient struct {
	*testClient
	txsByHash map[string]*types.Transaction
}

func (c *mempoolTxListClient) Wait(in *queue.Message) (*queue.Message, error) {
	if in.Ty == types.EventTxListByHash {
		req := in.GetData().(*types.ReqTxHashList)
		txs := make([]*types.Transaction, len(req.GetHashes()))
		for i, hash := range req.GetHashes() {
			txs[i] = c.txsByHash[hash]
		}
		return &queue.Message{Data: &types.ReplyTxList{Txs: txs}}, nil
	}
	return c.testClient.Wait(in)
}

func newMempoolTxListClient(cfg *types.Chain33Config, txs ...*types.Transaction) *mempoolTxListClient {
	txsByHash := make(map[string]*types.Transaction, len(txs))
	for _, tx := range txs {
		txsByHash[types.Bytes2Str(tx.Hash())] = tx
	}
	client := &mempoolTxListClient{testClient: &testClient{}, txsByHash: txsByHash}
	client.On("Send", mock.Anything, mock.Anything).Return(nil)
	client.On("GetConfig", mock.Anything).Return(cfg)
	return client
}

func testPreExecConfig() *types.Chain33Config {
	str := types.GetDefaultCfgstring()
	str = strings.Replace(str, "Title=\"local\"", "Title=\"chain33\"", 1)
	str += "\n[fork.sub.coins]\nEnable=0\nForkFriendExecer=0"
	return types.NewChain33Config(types.MergeCfg(types.ReadFile("../cmd/chain33/chain33.system.fork.toml"), str))
}

func TestPreExecBlockSkipsOnlyFullyVerifiedTxs(t *testing.T) {
	cfg := testPreExecConfig()
	addr, priv := Genaddress()

	newTx := func(key crypto.PrivKey, to string, amount int64) *types.Transaction {
		tx := CreateCoinsTx(cfg, key, to, amount)
		tx.Sign(types.SECP256K1, key)
		return tx
	}

	// 对照: mempool 返回与块内完全相同的已签名交易时, 可以跳过验签并继续执行, 不报 ErrSign。
	t.Run("identical signed tx is trusted", func(t *testing.T) {
		tx1 := newTx(priv, addr, 1)
		tx2 := newTx(priv, addr, 2)
		block := &types.Block{Height: 1, Txs: []*types.Transaction{tx1, tx2}}
		_, _, err := PreExecBlock(newMempoolTxListClient(cfg, tx1, tx2), nil, block, true, false, true)
		assert.NotEqual(t, types.ErrSign, err)
	})

	// 回归: mempool 里只有同Hash的诱饵(攻击者合法签名), 块内是换了公钥和签名的伪造交易,
	// 签名不同, 必须验签并拒绝。
	t.Run("replaced signature rejected despite same hash in mempool", func(t *testing.T) {
		honest := newTx(priv, addr, 1)
		_, victimPriv := Genaddress()
		forged := types.CloneTx(honest)
		forged.Signature = &types.Signature{
			Ty:        honest.Signature.Ty,
			Pubkey:    victimPriv.PubKey().Bytes(),
			Signature: []byte("forged signature"),
		}
		// 哈希不含签名, 换签名后 Hash 相同(漏洞成立的前提), 但签名字段不同。
		assert.Equal(t, honest.Hash(), forged.Hash())
		assert.NotEqual(t, honest.Signature.Pubkey, forged.Signature.Pubkey)
		assert.False(t, forged.CheckSign(1))

		other := newTx(priv, addr, 2)
		block := &types.Block{Height: 1, Txs: []*types.Transaction{forged, other}}
		_, _, err := PreExecBlock(newMempoolTxListClient(cfg, honest, other), nil, block, true, false, true)
		assert.Equal(t, types.ErrSign, err)
	})

	// 回归: 同哈希、同签名字节, 但 Header 被篡改, 签名实际已经失效, 也必须进入验签并被拒绝。
	t.Run("different header rejected despite same hash in mempool", func(t *testing.T) {
		honest := newTx(priv, addr, 1)
		tampered := types.CloneTx(honest)
		tampered.Header = []byte("tampered header")
		// Hash 不含 Header, 所以哈希仍相同; 但签名覆盖 Header, 篡改后验签失败。
		assert.Equal(t, honest.Hash(), tampered.Hash())
		assert.NotEqual(t, honest.GetHeader(), tampered.GetHeader())
		assert.False(t, tampered.CheckSign(1))

		other := newTx(priv, addr, 2)
		block := &types.Block{Height: 1, Txs: []*types.Transaction{tampered, other}}
		_, _, err := PreExecBlock(newMempoolTxListClient(cfg, honest, other), nil, block, true, false, true)
		assert.Equal(t, types.ErrSign, err)
	})
}
