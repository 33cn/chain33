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
// replyTxs 非 nil 时直接作为回包返回，用于构造与请求哈希列表不对齐的回包。
type mempoolTxListClient struct {
	*testClient
	txsByHash map[string]*types.Transaction
	replyTxs  []*types.Transaction
}

func (c *mempoolTxListClient) Wait(in *queue.Message) (*queue.Message, error) {
	if in.Ty == types.EventTxListByHash {
		if c.replyTxs != nil {
			return &queue.Message{Data: &types.ReplyTxList{Txs: c.replyTxs}}, nil
		}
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

// unexpectedReplyClient 对 EventTxListByHash 返回错误的消息类型。
type unexpectedReplyClient struct {
	*testClient
}

func (c *unexpectedReplyClient) Wait(in *queue.Message) (*queue.Message, error) {
	if in.Ty == types.EventTxListByHash {
		return &queue.Message{Data: &types.Reply{}}, nil
	}
	return c.testClient.Wait(in)
}

func newUnexpectedReplyClient(cfg *types.Chain33Config) *unexpectedReplyClient {
	client := &unexpectedReplyClient{testClient: &testClient{}}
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
	// CloneTx 共享 Signature 指针, 改动签名字段前先深拷贝。
	cloneWithSignature := func(tx *types.Transaction) *types.Transaction {
		clone := types.CloneTx(tx)
		clone.Signature = &types.Signature{
			Ty:        tx.Signature.Ty,
			Pubkey:    append([]byte(nil), tx.Signature.Pubkey...),
			Signature: append([]byte(nil), tx.Signature.Signature...),
		}
		return clone
	}

	// 对照: mempool 返回与块内完全相同的已签名交易时, 可以跳过验签并继续执行, 不报 ErrSign。
	t.Run("identical signed tx is trusted", func(t *testing.T) {
		tx1 := newTx(priv, addr, 1)
		tx2 := newTx(priv, addr, 2)
		block := &types.Block{Height: 1, Txs: []*types.Transaction{tx1, tx2}}
		_, _, err := PreExecBlock(newMempoolTxListClient(cfg, tx1, tx2), nil, block, true, false, true)
		assert.NotEqual(t, types.ErrSign, err)
	})

	// 正向钉住快路径: mempool 与块内逐字相同但签名无效, 快路径命中会跳过验签;
	// 若快路径失效改走全量验签, 必然得到 ErrSign。
	t.Run("fast path skips identical invalid tx", func(t *testing.T) {
		tx := newTx(priv, addr, 1)
		tx.Signature.Signature = []byte("invalid signature, identical on both sides")
		assert.False(t, tx.CheckSign(1))

		other := newTx(priv, addr, 2)
		block := &types.Block{Height: 1, Txs: []*types.Transaction{tx, other}}
		_, _, err := PreExecBlock(newMempoolTxListClient(cfg, tx, other), nil, block, true, false, true)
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

	// 回归: 只改 Ty / Pubkey / 签名字节 / Header 中的一项, 也必须进入验签并被拒绝。
	t.Run("single field change is not trusted", func(t *testing.T) {
		honest := newTx(priv, addr, 1)
		_, victimPriv := Genaddress()
		corruptedSig := append([]byte(nil), honest.Signature.Signature...)
		corruptedSig[0] ^= 0xff

		cases := []struct {
			name   string
			mutate func(tx *types.Transaction)
		}{
			{"ty", func(tx *types.Transaction) { tx.Signature.Ty = int32(types.ED25519) }},
			{"pubkey", func(tx *types.Transaction) {
				tx.Signature.Pubkey = append([]byte(nil), victimPriv.PubKey().Bytes()...)
			}},
			{"signature bytes", func(tx *types.Transaction) { tx.Signature.Signature = corruptedSig }},
			{"header", func(tx *types.Transaction) { tx.Header = []byte("tampered header") }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				variant := cloneWithSignature(honest)
				tc.mutate(variant)
				// Hash 不含 Signature/Header, 所以哈希仍相同; 但这是另一笔未验证过的数据。
				assert.Equal(t, honest.Hash(), variant.Hash())
				assert.False(t, variant.CheckSign(1))

				other := newTx(priv, addr, 2)
				block := &types.Block{Height: 1, Txs: []*types.Transaction{variant, other}}
				_, _, err := PreExecBlock(newMempoolTxListClient(cfg, honest, other), nil, block, true, false, true)
				assert.Equal(t, types.ErrSign, err)
			})
		}
	})
}

// TestPreExecBlockVerifiesAllOnReplyLengthMismatch 覆盖 mempool 回包项数与区块交易数不一致:
// 无法逐位对应时所有交易都必须走完整验签，不能用逐字相同的无效签名交易命中快路径。
func TestPreExecBlockVerifiesAllOnReplyLengthMismatch(t *testing.T) {
	cfg := testPreExecConfig()
	addr, priv := Genaddress()

	newTx := func(amount int64) *types.Transaction {
		tx := CreateCoinsTx(cfg, priv, addr, amount)
		tx.Sign(types.SECP256K1, priv)
		return tx
	}
	invalid := newTx(1)
	invalid.Signature.Signature = []byte("invalid signature, identical on both sides")
	assert.False(t, invalid.CheckSign(1))
	valid := newTx(2)

	cases := []struct {
		name     string
		blockTxs []*types.Transaction
		replyTxs []*types.Transaction
	}{
		{
			name:     "reply shorter than block",
			blockTxs: []*types.Transaction{invalid, valid},
			replyTxs: []*types.Transaction{invalid},
		},
		{
			name:     "reply longer than block",
			blockTxs: []*types.Transaction{invalid, valid},
			replyTxs: []*types.Transaction{invalid, valid, newTx(3)},
		},
		{
			name:     "reply with nil entry",
			blockTxs: []*types.Transaction{valid, invalid},
			replyTxs: []*types.Transaction{valid, nil},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newMempoolTxListClient(cfg, tc.blockTxs...)
			client.replyTxs = tc.replyTxs
			block := &types.Block{Height: 1, Txs: tc.blockTxs}
			_, _, err := PreExecBlock(client, nil, block, true, false, true)
			assert.Equal(t, types.ErrSign, err)
		})
	}
}

func TestPreExecBlockRejectsUnexpectedMempoolReply(t *testing.T) {
	cfg := testPreExecConfig()
	addr, priv := Genaddress()
	tx := CreateCoinsTx(cfg, priv, addr, 1)
	tx.Sign(types.SECP256K1, priv)
	block := &types.Block{Height: 1, Txs: []*types.Transaction{tx}}

	_, _, err := PreExecBlock(newUnexpectedReplyClient(cfg), nil, block, true, false, true)
	assert.Equal(t, types.ErrInvalidParam, err)
}
