// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"encoding/hex"
	"testing"

	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	qmocks "github.com/33cn/chain33/queue/mocks"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// init enables the CIP-002 driver for these wallet tests; the driver is disabled by
// default in a node and is enabled through crypto.enableTypes.
func init() {
	names, _ := crypto.GetCryptoList()
	enable := make([]string, 0, len(names))
	for _, name := range names {
		if name != "none" {
			enable = append(enable, name)
		}
	}
	crypto.Init(&crypto.Config{EnableTypes: enable, EnableHeight: map[string]int64{"leansphincs": 0}}, nil)
	address.Init(&address.Config{EnableHeight: map[string]int64{"pq": 0}})
}

// TestSignTypeForAddress pins the CIP-002 rule: a pq-v2 address is bound to
// leanSPHINCS, every other format keeps the caller's default.
func TestSignTypeForAddress(t *testing.T) {
	const def = types.SECP256K1
	if got := signTypeForAddress(def, types.PQAddressID); got != leansphincs.ID {
		t.Fatalf("pq address sign type=%d, want %d", got, leansphincs.ID)
	}
	if got := signTypeForAddress(def, int32(address.NormalVer)); got != def {
		t.Fatalf("btc address sign type=%d, want %d", got, def)
	}
	if got := signTypeForAddress(def, types.EthAddressID); got != def {
		t.Fatalf("eth address sign type=%d, want %d", got, def)
	}

	pqAddr := address.MustLoadDriver(types.PQAddressID).PubKeyToAddr(make([]byte, leansphincs.PubKeySize))
	if got := signTypeForAddrString(def, pqAddr); got != leansphincs.ID {
		t.Fatalf("pq address string sign type=%d, want %d", got, leansphincs.ID)
	}
	if got := signTypeForAddrString(def, "not-an-address"); got != def {
		t.Fatalf("unknown address sign type=%d, want %d", got, def)
	}
}

// TestProcSignRawTxSelectsPQCryptoForPQAddressID signs a transaction with a PQ seed
// through the raw-tx path while the wallet-wide sign type is still secp256k1. The
// address ID alone must select leanSPHINCS, and the signed transaction must verify.
func TestProcSignRawTxSelectsPQCryptoForPQAddressID(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: 100000}, nil)

	w := &Wallet{
		client:     qm,
		api:        api,
		SignType:   types.SECP256K1,
		lastHeader: &types.Header{},
	}

	seed := make([]byte, leansphincs.SeedSize)
	for i := range seed {
		seed[i] = byte(5*i + 2)
	}
	pqKey, err := leansphincs.Driver{}.PrivKeyFromBytes(seed)
	require.NoError(t, err)

	tx := &types.Transaction{
		Execer:  []byte("coins"),
		Payload: []byte("pq raw tx test"),
		Fee:     1,
		ChainID: cfg.GetChainID(),
	}
	signedHex, err := w.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:     hex.EncodeToString(types.Encode(tx)),
		Privkey:   hex.EncodeToString(seed),
		AddressID: types.PQAddressID,
		Expire:    "0",
	})
	require.NoError(t, err)

	signed, err := hex.DecodeString(signedHex)
	require.NoError(t, err)
	var out types.Transaction
	require.NoError(t, types.Decode(signed, &out))

	wantTy := types.EncodeSignID(leansphincs.ID, types.PQAddressID)
	require.Equal(t, wantTy, out.GetSignature().GetTy(), "-p 5 must select the PQ sign type")
	require.Len(t, out.GetSignature().GetSignature(), leansphincs.SigSize)
	require.True(t, out.CheckSign(1), "PQ transaction signed by the wallet must verify")
	requiredFee, err := out.GetRealFee(100000)
	require.NoError(t, err)
	require.GreaterOrEqual(t, out.GetFee(), requiredFee, "the fee must cover the 7,740-byte PQ signature")

	pub, err := leansphincs.Driver{}.PubKeyFromBytes(pqKey.PubKey().Bytes())
	require.NoError(t, err)
	wantFrom := address.MustLoadDriver(types.PQAddressID).PubKeyToAddr(pub.Bytes())
	require.Equal(t, wantFrom, out.From())
}

// TestProcSignRawTxKeepsLegacySignType checks the default path is untouched: without a
// bound address ID the wallet keeps signing with its configured crypto driver.
func TestProcSignRawTxKeepsLegacySignType(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: 1}, nil)

	w := &Wallet{
		client:     qm,
		api:        api,
		SignType:   types.SECP256K1,
		lastHeader: &types.Header{},
	}
	cr, err := crypto.Load(types.GetSignName("", w.SignType), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)

	tx := &types.Transaction{
		Execer:  []byte("coins"),
		Payload: []byte("legacy raw tx test"),
		Fee:     1,
		ChainID: cfg.GetChainID(),
	}
	signedHex, err := w.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(tx)),
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "0",
	})
	require.NoError(t, err)

	signed, err := hex.DecodeString(signedHex)
	require.NoError(t, err)
	var out types.Transaction
	require.NoError(t, types.Decode(signed, &out))
	require.Equal(t, types.EncodeSignID(types.SECP256K1, address.GetDefaultAddressID()),
		out.GetSignature().GetTy())
	require.True(t, out.CheckSign(1))
}
