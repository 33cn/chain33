// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package blockchain

import (
	"bytes"
	"errors"
	"io/ioutil"
	"os"
	"testing"

	dbm "github.com/33cn/chain33/common/db"
	"github.com/33cn/chain33/types"
	"github.com/golang/protobuf/proto"
	"github.com/stretchr/testify/require"
)

const (
	paraTxIndexTestTitle  = "user.p.test."
	paraTxIndexTestTitle2 = "user.p.test2."
	paraTxIndexTestHeight = int64(100)
	paraTxIndexTestPrefix = "CHAIN-paratx-index"
)

// regParaTxIndexBuilder 注册索引构建器, 用例结束后恢复原值
func regParaTxIndexBuilder(t *testing.T, builder types.ParaTxIndexBuilder) {
	old := types.GetParaTxIndexBuilder()
	types.RegParaTxIndexBuilder(builder)
	t.Cleanup(func() {
		types.RegParaTxIndexBuilder(old)
	})
}

func newParaTxIndexTestDB(t *testing.T) dbm.DB {
	dir, err := ioutil.TempDir("", "paratxindex")
	require.Nil(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dbm.NewDB("paratxindex", "memdb", dir, 1)
}

// stubParaTxIndexBuilder 返回固定索引的构建器, chain33侧用例不需要plugin参与
func stubParaTxIndexBuilder(cfg *types.Chain33Config, detail *types.BlockDetail) ([]*types.HeightParaIndex, error) {
	return []*types.HeightParaIndex{{
		Height: detail.Block.Height,
		Title:  paraTxIndexTestTitle,
		Hash:   detail.Block.Hash(cfg),
		Items: []*types.ParaTxIndexItem{
			{BaseIndex: 0, Ty: 0},
			{BaseIndex: 2, Ty: 10000, Tx: []byte("asset tx")},
		},
	}}, nil
}

// setParaTxIndexDigests 给手工构造的索引补齐digest, 模拟保存时chain33写入的摘要
func setParaTxIndexDigests(indexes ...*types.HeightParaIndex) []*types.HeightParaIndex {
	for _, index := range indexes {
		index.Digest = types.CalcParaTxIndexDigest(index)
	}
	return indexes
}

// TestParaTxIndexWithoutBuilder 未注册builder时不能产生任何索引数据
func TestParaTxIndexWithoutBuilder(t *testing.T) {
	regParaTxIndexBuilder(t, nil)
	require.Nil(t, types.GetParaTxIndexBuilder())

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	indexes, err := buildParaTxIndex(cfg, detail)
	require.NoError(t, err)
	require.Len(t, indexes, 0)

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.NoError(t, err)
	require.Len(t, kvs, 0)

	// 读路径必须拿不到索引, 调用方据此回退到读取区块体
	_, err = getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
	require.Error(t, err)
}

// TestParaTxIndexSaveReadDelete 索引的写入/读取/删除
func TestParaTxIndexSaveReadDelete(t *testing.T) {
	regParaTxIndexBuilder(t, stubParaTxIndexBuilder)
	require.NotNil(t, types.GetParaTxIndexBuilder())

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.NoError(t, err)
	require.NotEmpty(t, kvs)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}

	index, err := getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
	require.NoError(t, err)
	require.Equal(t, paraTxIndexTestHeight, index.GetHeight())
	require.Equal(t, paraTxIndexTestTitle, index.GetTitle())
	require.Equal(t, detail.Block.Hash(cfg), index.GetHash())
	require.Len(t, index.GetItems(), 2)

	// 其它高度/title读不到
	_, err = getParaTxIndex(db, paraTxIndexTestHeight+1, paraTxIndexTestTitle)
	require.Error(t, err)
	_, err = getParaTxIndex(db, paraTxIndexTestHeight, "user.p.other.")
	require.Error(t, err)

	delKvs, err := delParaTxIndexTable(db, paraTxIndexTestHeight)
	require.NoError(t, err)
	require.NotEmpty(t, delKvs)
	for _, kv := range delKvs {
		if len(kv.GetKey()) != 0 && kv.GetValue() == nil {
			require.NoError(t, db.Delete(kv.GetKey()))
		}
	}
	_, err = getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
	require.Error(t, err)
}

// TestParaTxIndexBuilderPanic 构建器panic不能影响区块保存
func TestParaTxIndexBuilderPanic(t *testing.T) {
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		panic("builder boom")
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	indexes, err := buildParaTxIndex(cfg, detail)
	require.Error(t, err)
	require.Nil(t, indexes)

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.Error(t, err)
	require.Len(t, kvs, 0)
}

// TestParaTxIndexEncodePanic builder正常返回但索引编码panic时,
// saveParaTxIndexForBlock必须返回错误且不产生任何KV, 不能向调用方panic
func TestParaTxIndexEncodePanic(t *testing.T) {
	// 非法UTF-8的title能通过user.p.前缀检查, 但proto序列化会失败并触发types.Encode panic
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		return []*types.HeightParaIndex{
			{Title: "user.p.\xff"},
		}, nil
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.Error(t, err)
	require.Empty(t, kvs)
}

// TestParaTxIndexOverridesBuilderHeightHash chain33必须用自己看到的height/hash覆盖builder的返回值,
// 否则索引行会落在错误的高度上, 回滚时删除不到, 读路径也可能返回错误的区块
func TestParaTxIndexOverridesBuilderHeightHash(t *testing.T) {
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		return []*types.HeightParaIndex{
			{
				Height: 999,
				Title:  paraTxIndexTestTitle,
				Hash:   []byte("wrong hash"),
				Items:  []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}},
			},
			nil, // nil元素必须被丢弃
		}, nil
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.NoError(t, err)
	require.NotEmpty(t, kvs)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}

	index, err := getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
	require.NoError(t, err)
	require.Equal(t, paraTxIndexTestHeight, index.GetHeight())
	require.Equal(t, detail.Block.Hash(cfg), index.GetHash())

	// builder给出的错误高度上不能留下孤儿行
	_, err = getParaTxIndex(db, 999, paraTxIndexTestTitle)
	require.Error(t, err)
}

// TestParaTxIndexDelBlockRollback 回滚删除区块时, 本高度所有title的索引都必须一起删除
func TestParaTxIndexDelBlockRollback(t *testing.T) {
	titles := []string{paraTxIndexTestTitle, paraTxIndexTestTitle2}
	regParaTxIndexBuilder(t, func(cfg *types.Chain33Config, detail *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		indexes := make([]*types.HeightParaIndex, 0, len(titles))
		for _, title := range titles {
			indexes = append(indexes, &types.HeightParaIndex{
				Height: detail.Block.Height,
				Title:  title,
				Hash:   detail.Block.Hash(cfg),
				Items:  []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}},
			})
		}
		return indexes, nil
	})

	chain := InitEnv()
	// 本用例只关心索引删除, 不记录block序列
	chain.isRecordBlockSequence = false
	db := newParaTxIndexTestDB(t)
	blockStore := NewBlockStore(chain, db, chain.client)
	require.NotNil(t, blockStore)

	txs := []*types.Transaction{
		{Execer: []byte("user.p.test.paracross"), Payload: []byte("tx1")},
	}
	receipts := []*types.ReceiptData{{Ty: types.ExecOk}}
	detail := &types.BlockDetail{
		Block:    &types.Block{Height: paraTxIndexTestHeight, Txs: txs},
		Receipts: receipts,
	}
	batch := blockStore.NewBatch(true)
	require.NoError(t, blockStore.saveBlockForTable(batch, detail, true, true))
	require.NoError(t, batch.Write())

	for _, title := range titles {
		_, err := getParaTxIndex(db, paraTxIndexTestHeight, title)
		require.NoError(t, err)
	}

	batch = blockStore.NewBatch(true)
	_, err := blockStore.DelBlock(batch, detail, 0)
	require.NoError(t, err)
	require.NoError(t, batch.Write())

	for _, title := range titles {
		_, err = getParaTxIndex(db, paraTxIndexTestHeight, title)
		require.Error(t, err)
	}
	for _, key := range dumpDBKeys(t, db) {
		require.False(t, bytes.HasPrefix(key, []byte(paraTxIndexTestPrefix)),
			"index row %s survived rollback", string(key))
	}
}

// dumpDBKeys 读出db中所有key
func dumpDBKeys(t *testing.T, db dbm.DB) [][]byte {
	it := db.Iterator(nil, nil, false)
	defer it.Close()
	var keys [][]byte
	for it.Next() {
		keys = append(keys, it.Key())
	}
	require.NoError(t, it.Error())
	return keys
}

// TestSaveBlockForTableIndexDelta 注册builder后新增的KV只能是索引表的记录,
// 未注册时saveBlockForTable写出的KV与不带索引逻辑时完全一致
func TestSaveBlockForTableIndexDelta(t *testing.T) {
	txs := []*types.Transaction{
		{Execer: []byte("user.p.test.paracross"), Payload: []byte("tx1")},
		{Execer: []byte("user.p.test.coins"), Payload: []byte("tx2")},
	}
	receipts := []*types.ReceiptData{{Ty: types.ExecOk}, {Ty: types.ExecOk}}

	write := func(register bool) map[string][]byte {
		if register {
			regParaTxIndexBuilder(t, stubParaTxIndexBuilder)
		} else {
			regParaTxIndexBuilder(t, nil)
		}
		chain := InitEnv()
		db := newParaTxIndexTestDB(t)
		blockStore := NewBlockStore(chain, db, chain.client)
		require.NotNil(t, blockStore)

		detail := &types.BlockDetail{
			Block:    &types.Block{Height: paraTxIndexTestHeight, Txs: txs},
			Receipts: receipts,
		}
		batch := blockStore.NewBatch(true)
		require.NoError(t, blockStore.saveBlockForTable(batch, detail, true, true))
		require.NoError(t, batch.Write())

		values := make(map[string][]byte)
		for _, key := range dumpDBKeys(t, db) {
			value, err := db.Get(key)
			require.NoError(t, err)
			values[string(key)] = value
		}
		return values
	}

	without := write(false)
	with := write(true)

	// 未注册builder时不能有任何索引记录
	for key := range without {
		require.False(t, bytes.HasPrefix([]byte(key), []byte(paraTxIndexTestPrefix)),
			"unexpected index key %s", key)
	}
	// 注册builder后, 新增的key必须全部是索引记录
	added := 0
	for key, value := range with {
		if _, exist := without[key]; exist {
			require.True(t, bytes.Equal(without[key], value), "value changed for key %s", key)
			continue
		}
		require.True(t, bytes.HasPrefix([]byte(key), []byte(paraTxIndexTestPrefix)),
			"unexpected extra key %s", key)
		added++
	}
	require.True(t, added > 0, "no index key added")
	// 反之, 未注册时也不能比注册时多出key
	for key := range without {
		_, exist := with[key]
		require.True(t, exist, "key %s missing when builder registered", key)
	}
	t.Logf("keys without builder: %d, with builder: %d", len(without), len(with))
}

// TestParaTxIndexBuilderErrorWritesNothing builder返回错误时, saveParaTxIndexForBlock
// 必须把错误返回给调用方, 并且不能写入任何索引数据
func TestParaTxIndexBuilderErrorWritesNothing(t *testing.T) {
	buildErr := errors.New("builder failed")
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		return nil, buildErr
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.ErrorIs(t, err, buildErr)
	require.Len(t, kvs, 0)
	for _, key := range dumpDBKeys(t, db) {
		require.False(t, bytes.HasPrefix(key, []byte(paraTxIndexTestPrefix)),
			"index row %s written after builder error", string(key))
	}
}

// TestParaTxIndexGetValidatesHashAndRequest 服务端必须校验请求参数和hash,
// hash不一致时返回ErrNotFound, 调用方据此回退到读取区块体
func TestParaTxIndexGetValidatesHashAndRequest(t *testing.T) {
	chain := InitEnv()
	blockStore := NewBlockStore(chain, newParaTxIndexTestDB(t), chain.client)
	chain.blockStore = blockStore

	storedHash := []byte("stored-block-hash")
	kvs, err := saveParaTxIndexTable(blockStore.db, setParaTxIndexDigests(&types.HeightParaIndex{
		Height: paraTxIndexTestHeight,
		Title:  paraTxIndexTestTitle,
		Hash:   storedHash,
		Items:  []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}},
	}))
	require.NoError(t, err)
	require.NotEmpty(t, kvs)
	for _, kv := range kvs {
		require.NoError(t, blockStore.db.Set(kv.GetKey(), kv.GetValue()))
	}

	// hash一致时返回索引
	index, err := chain.GetParaTxIndex(&types.ReqParaTxIndex{
		Height: paraTxIndexTestHeight, Title: paraTxIndexTestTitle, Hash: storedHash,
	})
	require.NoError(t, err)
	require.Equal(t, storedHash, index.GetHash())

	// hash为空表示不校验
	index, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{
		Height: paraTxIndexTestHeight, Title: paraTxIndexTestTitle,
	})
	require.NoError(t, err)
	require.Equal(t, storedHash, index.GetHash())

	// hash不一致时返回ErrNotFound
	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{
		Height: paraTxIndexTestHeight, Title: paraTxIndexTestTitle, Hash: []byte("other-hash"),
	})
	require.ErrorIs(t, err, types.ErrNotFound)

	// 非法请求
	_, err = chain.GetParaTxIndex(nil)
	require.ErrorIs(t, err, types.ErrInvalidParam)
	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{Height: -1, Title: paraTxIndexTestTitle})
	require.ErrorIs(t, err, types.ErrInvalidParam)
	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{Height: paraTxIndexTestHeight, Title: ""})
	require.ErrorIs(t, err, types.ErrInvalidParam)
	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{Height: paraTxIndexTestHeight, Title: "other.title."})
	require.ErrorIs(t, err, types.ErrInvalidParam)
}

// TestParaTxIndexDelBlockWithoutIndex 未注册builder时索引表为空,
// DelBlock不能把"本高度没有索引"当成错误
func TestParaTxIndexDelBlockWithoutIndex(t *testing.T) {
	regParaTxIndexBuilder(t, nil)

	chain := InitEnv()
	chain.isRecordBlockSequence = false
	blockStore := NewBlockStore(chain, newParaTxIndexTestDB(t), chain.client)
	require.NotNil(t, blockStore)

	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}
	batch := blockStore.NewBatch(true)
	_, err := blockStore.DelBlock(batch, detail, 0)
	require.NoError(t, err)
}

// TestParaTxIndexDelBlockPropagatesDeleteError 索引读取失败时DelBlock必须返回错误,
// 不能静默丢索引导致回滚后读到过期数据
func TestParaTxIndexDelBlockPropagatesDeleteError(t *testing.T) {
	regParaTxIndexBuilder(t, stubParaTxIndexBuilder)

	chain := InitEnv()
	chain.isRecordBlockSequence = false
	db := newParaTxIndexTestDB(t)
	blockStore := NewBlockStore(chain, db, chain.client)
	require.NotNil(t, blockStore)

	detail := &types.BlockDetail{
		Block: &types.Block{
			Height: paraTxIndexTestHeight,
			Txs:    []*types.Transaction{{Execer: []byte("user.p.test.paracross"), Payload: []byte("tx1")}},
		},
		Receipts: []*types.ReceiptData{{Ty: types.ExecOk}},
	}
	batch := blockStore.NewBatch(true)
	require.NoError(t, blockStore.saveBlockForTable(batch, detail, true, true))
	require.NoError(t, batch.Write())

	// 把索引数据行写坏, 让ListIndex读取该行时返回ErrDecode; 索引项本身仍在,
	// 因此这不是"本高度没有索引"的正常空表情况
	dataKey := append([]byte("CHAIN-paratx-index-paratxindex-d-"),
		calcHeightTitleKey(paraTxIndexTestHeight, paraTxIndexTestTitle)...)
	require.NoError(t, db.Set(dataKey, []byte{0x64, 0, 0, 0, 0, 0, 0, 0, 0}))

	batch = blockStore.NewBatch(true)
	_, err := blockStore.DelBlock(batch, detail, 0)
	require.Error(t, err)
}

// TestParaTxIndexGetCorruptedRowReturnsNotFound 索引行损坏时读路径归一化为ErrNotFound,
// 调用方据此回退到读取区块体; 删除路径仍必须把损坏行当错误返回
func TestParaTxIndexGetCorruptedRowReturnsNotFound(t *testing.T) {
	chain := InitEnv()
	blockStore := NewBlockStore(chain, newParaTxIndexTestDB(t), chain.client)
	chain.blockStore = blockStore

	kvs, err := saveParaTxIndexTable(blockStore.db, setParaTxIndexDigests(&types.HeightParaIndex{
		Height: paraTxIndexTestHeight,
		Title:  paraTxIndexTestTitle,
		Hash:   []byte("stored-block-hash"),
		Items:  []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}},
	}))
	require.NoError(t, err)
	for _, kv := range kvs {
		require.NoError(t, blockStore.db.Set(kv.GetKey(), kv.GetValue()))
	}

	// 写坏数据行, 让GetData解码失败
	dataKey := append([]byte("CHAIN-paratx-index-paratxindex-d-"),
		calcHeightTitleKey(paraTxIndexTestHeight, paraTxIndexTestTitle)...)
	require.NoError(t, blockStore.db.Set(dataKey, []byte{0x64, 0, 0, 0, 0, 0, 0, 0, 0}))

	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{
		Height: paraTxIndexTestHeight, Title: paraTxIndexTestTitle,
	})
	require.ErrorIs(t, err, types.ErrNotFound)

	// 删除路径不能归一化, 损坏行必须向上暴露为错误
	_, err = delParaTxIndexTable(blockStore.db, paraTxIndexTestHeight)
	require.Error(t, err)
}

// TestParaTxIndexSkipsInvalidTitle builder返回的title不以user.p.开头时,
// 不能写入读不出来的索引行, 合法条目照常写入
func TestParaTxIndexSkipsInvalidTitle(t *testing.T) {
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		return []*types.HeightParaIndex{
			{Title: ""},
			{Title: "other.title."},
			{Title: paraTxIndexTestTitle, Items: []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}}},
		}, nil
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.NoError(t, err)
	require.NotEmpty(t, kvs)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}

	index, err := getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
	require.NoError(t, err)
	require.Equal(t, paraTxIndexTestTitle, index.GetTitle())
	_, err = getParaTxIndex(db, paraTxIndexTestHeight, "")
	require.Error(t, err)
	_, err = getParaTxIndex(db, paraTxIndexTestHeight, "other.title.")
	require.Error(t, err)
}

// TestSaveBlockForTableIgnoresParaTxIndexBuilderFailure 区块保存入口上,
// builder panic或返回错误都不能阻塞区块保存, 写出的KV与未注册builder时一致,
// 且不能有任何索引行
func TestSaveBlockForTableIgnoresParaTxIndexBuilderFailure(t *testing.T) {
	buildErr := errors.New("builder failed")
	cases := []struct {
		name    string
		builder types.ParaTxIndexBuilder
	}{
		{"panic", func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
			panic("builder boom")
		}},
		{"error", func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
			return nil, buildErr
		}},
		{"encode panic", func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
			return []*types.HeightParaIndex{{Title: "user.p.\xff"}}, nil
		}},
	}
	txs := []*types.Transaction{
		{Execer: []byte("user.p.test.paracross"), Payload: []byte("tx1")},
	}
	receipts := []*types.ReceiptData{{Ty: types.ExecOk}}

	write := func(t *testing.T, builder types.ParaTxIndexBuilder) map[string][]byte {
		regParaTxIndexBuilder(t, builder)
		chain := InitEnv()
		db := newParaTxIndexTestDB(t)
		blockStore := NewBlockStore(chain, db, chain.client)
		require.NotNil(t, blockStore)

		detail := &types.BlockDetail{
			Block:    &types.Block{Height: paraTxIndexTestHeight, Txs: txs},
			Receipts: receipts,
		}
		batch := blockStore.NewBatch(true)
		require.NoError(t, blockStore.saveBlockForTable(batch, detail, true, true))
		require.NoError(t, batch.Write())

		values := make(map[string][]byte)
		for _, key := range dumpDBKeys(t, db) {
			value, err := db.Get(key)
			require.NoError(t, err)
			values[string(key)] = value
		}
		return values
	}

	baseline := write(t, nil)
	require.NotEmpty(t, baseline)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := write(t, c.builder)
			for key := range got {
				require.False(t, bytes.HasPrefix([]byte(key), []byte(paraTxIndexTestPrefix)),
					"unexpected index key %s", key)
			}
			require.Equal(t, baseline, got)
		})
	}
}

// TestParaTxIndexReindexDelRemovesIndex 回放del序列时, 该高度的索引必须删除,
// 相邻高度和其它title的索引不受影响
func TestParaTxIndexReindexDelRemovesIndex(t *testing.T) {
	chain := InitEnv()
	db := newParaTxIndexTestDB(t)
	blockStore := NewBlockStore(chain, db, chain.client)
	chain.blockStore = blockStore
	blockStore.saveSequence = true

	height := paraTxIndexTestHeight
	txs := []*types.Transaction{{Execer: []byte("user.p.test.paracross"), Payload: []byte("tx1")}}
	block := &types.Block{Height: height, Txs: txs}
	hash := block.Hash(chain.client.GetConfig())

	// 构造旧格式(header/body拆分)的区块, 供loadBlockByHashOld读取
	batch := blockStore.NewBatch(true)
	batch.Set(calcHashToBlockHeaderKey(hash), types.Encode(&types.Header{Height: height}))
	batch.Set(calcHashToBlockBodyKey(hash), types.Encode(&types.BlockBody{Height: height, Hash: hash, Txs: txs}))
	require.NoError(t, batch.Write())

	// 序列0为add(满足序列必须从0开始), 序列1为del记录
	batch = blockStore.NewBatch(true)
	seq, err := blockStore.saveBlockSequence(batch, []byte("add-hash"), 0, types.AddBlock, 0)
	require.NoError(t, err)
	require.Equal(t, int64(0), seq)
	require.NoError(t, batch.Write())

	batch = blockStore.NewBatch(true)
	seq, err = blockStore.saveBlockSequence(batch, hash, height, types.DelBlock, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), seq)
	require.NoError(t, batch.Write())

	kvs, err := saveParaTxIndexTable(blockStore.db, setParaTxIndexDigests(
		&types.HeightParaIndex{Height: height - 1, Title: paraTxIndexTestTitle, Hash: []byte("h-1"), Items: []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}}},
		&types.HeightParaIndex{Height: height, Title: paraTxIndexTestTitle, Hash: []byte("h0a"), Items: []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}}},
		&types.HeightParaIndex{Height: height, Title: paraTxIndexTestTitle2, Hash: []byte("h0b"), Items: []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}}},
		&types.HeightParaIndex{Height: height + 1, Title: paraTxIndexTestTitle, Hash: []byte("h+1"), Items: []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}}},
	))
	require.NoError(t, err)
	require.NotEmpty(t, kvs)
	for _, kv := range kvs {
		require.NoError(t, blockStore.db.Set(kv.GetKey(), kv.GetValue()))
	}

	require.NoError(t, chain.reIndexForTableOne(1, 1, true))

	_, err = getParaTxIndex(blockStore.db, height, paraTxIndexTestTitle)
	require.Error(t, err)
	_, err = getParaTxIndex(blockStore.db, height, paraTxIndexTestTitle2)
	require.Error(t, err)

	index, err := getParaTxIndex(blockStore.db, height-1, paraTxIndexTestTitle)
	require.NoError(t, err)
	require.Equal(t, []byte("h-1"), index.GetHash())
	index, err = getParaTxIndex(blockStore.db, height+1, paraTxIndexTestTitle)
	require.NoError(t, err)
	require.Equal(t, []byte("h+1"), index.GetHash())
}

// TestParaTxIndexDigestSavedAndVerified 保存后读出的索引带正确digest,
// builder写入的版本/指纹被保留, 且计算digest不修改传入对象
func TestParaTxIndexDigestSavedAndVerified(t *testing.T) {
	regParaTxIndexBuilder(t, stubParaTxIndexBuilder)

	chain := InitEnv()
	db := newParaTxIndexTestDB(t)
	blockStore := NewBlockStore(chain, db, chain.client)
	chain.blockStore = blockStore

	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}
	kvs, err := saveParaTxIndexForBlock(chain.client.GetConfig(), db, detail)
	require.NoError(t, err)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}

	index, err := chain.GetParaTxIndex(&types.ReqParaTxIndex{
		Height: paraTxIndexTestHeight, Title: paraTxIndexTestTitle,
	})
	require.NoError(t, err)
	require.NotEmpty(t, index.GetDigest())
	require.True(t, types.VerifyParaTxIndexDigest(index))
	require.Equal(t, index.GetDigest(), types.CalcParaTxIndexDigest(index))

	// 计算digest不能修改传入对象
	before := proto.Clone(index).(*types.HeightParaIndex)
	digest := types.CalcParaTxIndexDigest(index)
	require.Equal(t, index.GetDigest(), digest)
	require.True(t, proto.Equal(before, index))
}

// TestParaTxIndexDigestOverridesBuilderDigest builder自带的digest必须被覆盖,
// builderVersion/builderFingerprint原样保留
func TestParaTxIndexDigestOverridesBuilderDigest(t *testing.T) {
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, _ *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		return []*types.HeightParaIndex{{
			Title:              paraTxIndexTestTitle,
			BuilderVersion:     3,
			BuilderFingerprint: []byte("fingerprint"),
			Digest:             []byte("forged"),
			Items:              []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 0}},
		}}, nil
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	chain := InitEnv()
	blockStore := NewBlockStore(chain, db, chain.client)
	chain.blockStore = blockStore
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}
	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.NoError(t, err)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}
	index, err := getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
	require.NoError(t, err)
	require.Equal(t, uint32(3), index.GetBuilderVersion())
	require.Equal(t, []byte("fingerprint"), index.GetBuilderFingerprint())
	require.NotEqual(t, []byte("forged"), index.GetDigest())
	require.True(t, types.VerifyParaTxIndexDigest(index))
}

// TestParaTxIndexDigestTamper 篡改内容或digest(篡改/删除/清空)后,
// GetParaTxIndex必须返回ErrNotFound, 调用方据此回退到读取区块体
func TestParaTxIndexDigestTamper(t *testing.T) {
	regParaTxIndexBuilder(t, stubParaTxIndexBuilder)

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	for _, tc := range []struct {
		name   string
		tamper func(index *types.HeightParaIndex)
	}{
		{"item content", func(index *types.HeightParaIndex) {
			index.Items[0].Ty = 10000
			index.Items[0].Tx = []byte("tampered tx")
		}},
		{"digest", func(index *types.HeightParaIndex) {
			index.Digest[0] ^= 0xff
		}},
		{"digest removed", func(index *types.HeightParaIndex) {
			index.Digest = nil
		}},
		{"digest emptied", func(index *types.HeightParaIndex) {
			index.Digest = []byte{}
		}},
		{"builder fields changed", func(index *types.HeightParaIndex) {
			index.BuilderVersion++
		}},
		{"builder fingerprint changed", func(index *types.HeightParaIndex) {
			index.BuilderFingerprint = []byte("tampered fingerprint")
		}},
		{"hash changed", func(index *types.HeightParaIndex) {
			index.Hash = []byte("tampered block hash")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newParaTxIndexTestDB(t)
			chain := InitEnv()
			blockStore := NewBlockStore(chain, db, chain.client)
			chain.blockStore = blockStore
			detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

			kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
			require.NoError(t, err)
			for _, kv := range kvs {
				require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
			}

			// 先确认原始数据可读
			index, err := getParaTxIndex(db, paraTxIndexTestHeight, paraTxIndexTestTitle)
			require.NoError(t, err)

			// 构造篡改后的索引并直接写回数据行(绕过保存时重新计算digest)
			tampered := proto.Clone(index).(*types.HeightParaIndex)
			tc.tamper(tampered)
			// saveParaTxIndexTable 不会重算digest, 用于模拟被篡改的存储内容
			kvs, err = saveParaTxIndexTable(db, []*types.HeightParaIndex{tampered})
			require.NoError(t, err)
			for _, kv := range kvs {
				require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
			}

			_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{
				Height: paraTxIndexTestHeight, Title: paraTxIndexTestTitle,
			})
			require.ErrorIs(t, err, types.ErrNotFound)
		})
	}
}

// TestParaTxIndexDigestCoversAllFields 摘要必须覆盖digest以外的全部字段
func TestParaTxIndexDigestCoversAllFields(t *testing.T) {
	base := &types.HeightParaIndex{
		Height:             paraTxIndexTestHeight,
		Title:              paraTxIndexTestTitle,
		Hash:               []byte("block-hash"),
		BaseHashCount:      2,
		Items:              []*types.ParaTxIndexItem{{BaseIndex: 0, Ty: 10000, Tx: []byte("tx")}},
		BuilderVersion:     1,
		BuilderFingerprint: []byte("fingerprint"),
	}
	base.Digest = types.CalcParaTxIndexDigest(base)
	require.True(t, types.VerifyParaTxIndexDigest(base))

	for _, tc := range []struct {
		name   string
		tamper func(index *types.HeightParaIndex)
	}{
		{"height", func(index *types.HeightParaIndex) { index.Height++ }},
		{"title", func(index *types.HeightParaIndex) { index.Title = paraTxIndexTestTitle2 }},
		{"hash", func(index *types.HeightParaIndex) { index.Hash = []byte("other-hash") }},
		{"base hash count", func(index *types.HeightParaIndex) { index.BaseHashCount++ }},
		{"items", func(index *types.HeightParaIndex) { index.Items[0].BaseIndex++ }},
		{"builder version", func(index *types.HeightParaIndex) { index.BuilderVersion++ }},
		{"builder fingerprint", func(index *types.HeightParaIndex) { index.BuilderFingerprint = []byte("other") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tampered := proto.Clone(base).(*types.HeightParaIndex)
			tc.tamper(tampered)
			// 任一字段变化都必须改变摘要, 否则原digest在字段被篡改后仍能通过校验
			require.NotEqual(t, base.Digest, types.CalcParaTxIndexDigest(tampered))
			require.False(t, types.VerifyParaTxIndexDigest(tampered))
		})
	}
}

// TestParaTxIndexDigestMultipleTitles builder返回多个title时, 每个title各自写入
// 独立digest, 篡改其中一个不影响另一个
func TestParaTxIndexDigestMultipleTitles(t *testing.T) {
	titles := []string{paraTxIndexTestTitle, paraTxIndexTestTitle2}
	regParaTxIndexBuilder(t, func(_ *types.Chain33Config, detail *types.BlockDetail) ([]*types.HeightParaIndex, error) {
		indexes := make([]*types.HeightParaIndex, 0, len(titles))
		for i, title := range titles {
			indexes = append(indexes, &types.HeightParaIndex{
				Height:             detail.Block.Height,
				Title:              title,
				Hash:               detail.Block.Hash(types.NewChain33Config(types.GetDefaultCfgstring())),
				BuilderVersion:     uint32(i + 1),
				BuilderFingerprint: []byte(title),
				Items:              []*types.ParaTxIndexItem{{BaseIndex: uint32(i), Ty: 10000, Tx: []byte(title)}},
			})
		}
		return indexes, nil
	})

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	db := newParaTxIndexTestDB(t)
	chain := InitEnv()
	blockStore := NewBlockStore(chain, db, chain.client)
	chain.blockStore = blockStore
	detail := &types.BlockDetail{Block: &types.Block{Height: paraTxIndexTestHeight}}

	kvs, err := saveParaTxIndexForBlock(cfg, db, detail)
	require.NoError(t, err)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}

	for i, title := range titles {
		index, err := chain.GetParaTxIndex(&types.ReqParaTxIndex{Height: paraTxIndexTestHeight, Title: title})
		require.NoError(t, err)
		require.Equal(t, uint32(i+1), index.GetBuilderVersion())
		require.Equal(t, []byte(title), index.GetBuilderFingerprint())
		require.True(t, types.VerifyParaTxIndexDigest(index))
	}

	// 篡改第一个title的内容, 第二个title仍可读
	first, err := getParaTxIndex(db, paraTxIndexTestHeight, titles[0])
	require.NoError(t, err)
	tampered := proto.Clone(first).(*types.HeightParaIndex)
	tampered.Items[0].Tx = []byte("tampered")
	kvs, err = saveParaTxIndexTable(db, []*types.HeightParaIndex{tampered})
	require.NoError(t, err)
	for _, kv := range kvs {
		require.NoError(t, db.Set(kv.GetKey(), kv.GetValue()))
	}
	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{Height: paraTxIndexTestHeight, Title: titles[0]})
	require.ErrorIs(t, err, types.ErrNotFound)
	_, err = chain.GetParaTxIndex(&types.ReqParaTxIndex{Height: paraTxIndexTestHeight, Title: titles[1]})
	require.NoError(t, err)
}
