// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"strconv"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

func TestPQSignCounterPersistsPerAddress(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, _ := newPQTestWallet(t, cfg)
	pqKey := pqTestKey(t)
	signID := types.EncodeSignID(types.PQCryptoID, types.PQAddressID)

	tx := &types.Transaction{Execer: []byte("coins"), ChainID: cfg.GetChainID()}
	require.NoError(t, wallet.signTx(tx, signID, pqKey))
	addr := tx.From()
	usage, err := wallet.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.Equal(t, uint64(1), usage.Count)
	require.Equal(t, uint64(leansphincs.MaxSignatures), usage.Limit)
	require.False(t, usage.RotationNeeded)

	tx2 := &types.Transaction{Execer: []byte("coins"), ChainID: cfg.GetChainID()}
	require.NoError(t, wallet.signTx(tx2, signID, pqKey))
	usage, err = wallet.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.Equal(t, uint64(2), usage.Count)

	// A new wallet store over the same DB sees the persisted count.
	wallet2 := &Wallet{walletStore: newStore(wallet.walletStore.GetDB())}
	usage, err = wallet2.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.Equal(t, uint64(2), usage.Count)

	// A fresh address has no persisted counter and reports zero.
	fresh := address.PubKeyToAddr(types.PQAddressID, make([]byte, leansphincs.PubKeySize))
	usage, err = wallet.GetPQSignUsage(fresh)
	require.NoError(t, err)
	require.Equal(t, uint64(0), usage.Count)
	require.False(t, usage.RotationNeeded)
}

func TestLegacySignatureDoesNotUsePQCounter(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, _ := newPQTestWallet(t, cfg)
	cr, err := crypto.Load(types.GetSignName("", types.SECP256K1), -1)
	require.NoError(t, err)
	priv, err := cr.GenKey()
	require.NoError(t, err)
	signID := types.EncodeSignID(types.SECP256K1, address.DefaultID)
	tx := &types.Transaction{Execer: []byte("coins"), ChainID: cfg.GetChainID()}
	require.NoError(t, wallet.signTx(tx, signID, priv))
	usage, err := wallet.GetPQSignUsage(tx.From())
	require.NoError(t, err)
	require.Equal(t, uint64(0), usage.Count)
	_, err = wallet.walletStore.Get(CalcPQSignCountKey(tx.From()))
	require.ErrorIs(t, err, types.ErrNotFound)
}

func TestPQSignCounterWarnsForRotation(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, _ := newPQTestWallet(t, cfg)
	pqKey := pqTestKey(t)
	signID := types.EncodeSignID(types.PQCryptoID, types.PQAddressID)
	tx := &types.Transaction{Execer: []byte("coins"), ChainID: cfg.GetChainID()}
	// Prime the persisted counter just below the warning threshold.
	addr := addressOfKey(pqKey)
	count := uint64(leansphincs.MaxSignatures)*9/10 - 1
	require.NoError(t, wallet.walletStore.Set(CalcPQSignCountKey(addr), []byte(strconv.FormatUint(count, 10))))

	require.NoError(t, wallet.signTx(tx, signID, pqKey))
	require.Equal(t, addr, tx.From())
	usage, err := wallet.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.Equal(t, count+1, usage.Count)
	require.Equal(t, uint64(leansphincs.MaxSignatures)*9/10, usage.WarnThreshold)
	require.True(t, usage.RotationNeeded)
}

func addressOfKey(key crypto.PrivKey) string {
	return address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
}
