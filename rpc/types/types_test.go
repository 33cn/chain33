// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"encoding/json"
	"testing"

	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestDecodeUserWrite(t *testing.T) {
	payload := []byte("#md#hello#world")
	data := decodeUserWrite(payload)
	assert.Equal(t, data, &types.UserWrite{Topic: "md", Content: "hello#world"})

	payload = []byte("hello#world")
	data = decodeUserWrite(payload)
	assert.Equal(t, data, &types.UserWrite{Topic: "", Content: "hello#world"})

	payload = []byte("123#hello#wzw")
	data = decodeUserWrite(payload)
	assert.NotEqual(t, data, &types.UserWrite{Topic: "123", Content: "hello#world"})
}

func TestDecodeTx(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	tx := types.Transaction{
		Execer:  []byte(cfg.ExecName("coin")),
		Payload: []byte("342412abcd"),
		Nonce:   8978167239,
		To:      "1asd234dsf43fds",
		ChainID: cfg.GetChainID(),
	}

	data, err := DecodeTx(&tx, types.DefaultCoinPrecision)
	assert.NotNil(t, data)
	assert.Nil(t, err)

	tx.Execer = []byte(cfg.ExecName("coins"))
	data, err = DecodeTx(&tx, types.DefaultCoinPrecision)
	assert.NotNil(t, data)
	assert.Nil(t, err)

	tx = types.Transaction{
		Execer:  []byte(cfg.ExecName("hashlock")),
		Payload: []byte("34"),
		Nonce:   8978167239,
		To:      "1asd234dsf43fds",
		ChainID: cfg.GetChainID(),
	}

	t.Log(string(tx.Execer))
	data, err = DecodeTx(&tx, types.DefaultCoinPrecision)
	assert.NotNil(t, data)
	assert.Nil(t, err)
}

func TestDecodeTxVersion(t *testing.T) {
	for _, version := range []int32{0, 1, -1} {
		tx := &types.Transaction{Execer: []byte("coins"), Version: version}
		result, err := DecodeTx(tx, types.DefaultCoinPrecision)
		assert.NoError(t, err)
		data, err := json.Marshal(result)
		assert.NoError(t, err)
		var fields map[string]json.RawMessage
		assert.NoError(t, json.Unmarshal(data, &fields))
		if version == 0 {
			assert.NotContains(t, fields, "version")
		} else {
			want, _ := json.Marshal(version)
			assert.Equal(t, string(want), string(fields["version"]))
		}
	}
}

func TestDecodeLog(t *testing.T) {
	execer := []byte("coins")
	log := &ReceiptLog{}
	receipt := &ReceiptData{Ty: 2, Logs: []*ReceiptLog{log}}
	_, err := DecodeLog(execer, receipt)
	assert.NoError(t, err)
}

func TestConvertWalletTxDetailToJSON(t *testing.T) {
	// 需要先注册执行器类型
	types.NewChain33Config(types.GetDefaultCfgstring())

	tx := &types.Transaction{Execer: []byte("coins")}
	log := &types.ReceiptLog{Ty: 0, Log: []byte("test")}
	receipt := &types.ReceiptData{Ty: 0, Logs: []*types.ReceiptLog{log}}
	detail := &types.WalletTxDetail{Tx: tx, Receipt: receipt}
	in := &types.WalletTxDetails{TxDetails: []*types.WalletTxDetail{detail}}
	out := &WalletTxDetails{}
	err := ConvertWalletTxDetailToJSON(in, out, "coins", types.DefaultCoinPrecision)
	assert.NoError(t, err)

	//test withdraw swap from to
	detail.Fromaddr = "from"
	detail.Tx.Payload, err = common.FromHex("0x180322301080c2d72f2205636f696e732a22314761485970576d71414a7371527772706f4e6342385676674b7453776a63487174")
	assert.NoError(t, err)
	tx.To = "to"
	out = &WalletTxDetails{}
	err = ConvertWalletTxDetailToJSON(in, out, "coins", types.DefaultCoinPrecision)
	assert.NoError(t, err)
	assert.Equal(t, "to", out.TxDetails[0].FromAddr)
	assert.Equal(t, "from", detail.Tx.To)
}

func TestServer(t *testing.T) {
	api := &mocks.QueueProtocolAPI{}
	ch := ChannelClient{QueueProtocolAPI: api}
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	api.On("GetConfig", mock.Anything).Return(cfg)
	ch.Init("test", nil, nil, nil)
	db := ch.GetCoinsAccountDB()
	assert.NotNil(t, db)
}

func TestDecodeTx2(t *testing.T) {
	// 需要先注册执行器类型
	types.NewChain33Config(types.GetDefaultCfgstring())
	bdata, err := common.FromHex("0a05636f696e73121018010a0c108084af5f1a05310a320a3320e8b31b30b9b69483d7f9d3f04c3a22314b67453376617969715a4b6866684d66744e3776743267447639486f4d6b393431")
	assert.Nil(t, err)
	var r types.Transaction
	err = types.Decode(bdata, &r)
	assert.Nil(t, err)
	data, err := DecodeTx(&r, types.DefaultCoinPrecision)
	assert.Nil(t, err)
	jsondata, err := json.Marshal(data)
	assert.Nil(t, err)
	assert.Equal(t, string(jsondata), `{"execer":"coins","payload":{"transfer":{"cointoken":"","amount":"200000000","note":"1\n2\n3","to":""},"ty":1},"rawPayload":"0x18010a0c108084af5f1a05310a320a33","signature":{"ty":0,"pubkey":"","signature":""},"fee":449000,"feefmt":"0.0045","expire":0,"nonce":5539796760414985017,"from":"1HT7xU2Ngenf7D4yocz2SAcnNLW7rK8d4E","to":"1KgE3vayiqZKhfhMftN7vt2gDv9HoMk941","hash":"0x6f9d543a345f6e17d8c3cc5f846c22570acf3b4b5851f48d0c2be5459d90c410"}`)
}
