// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"encoding/hex"
	"testing"

	"github.com/33cn/chain33/account"
	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	dbm "github.com/33cn/chain33/common/db"
	"github.com/33cn/chain33/queue"
	qmocks "github.com/33cn/chain33/queue/mocks"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/wallet/bipwallet"
	wcom "github.com/33cn/chain33/wallet/common"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// newPQTestWallet builds a wallet backed by an in-memory store. The wallet-wide sign
// type stays secp256k1 on purpose: a pq-v2 address has to select leanSPHINCS itself.
func newPQTestWallet(t *testing.T, cfg *types.Chain33Config) (*Wallet, *qmocks.Client, *mocks.QueueProtocolAPI) {
	t.Helper()
	// Wallet policies rescan transactions through the blockchain module. These cases
	// exercise signing and account derivation, so run them without the background
	// policy workers and restore the registry afterwards.
	origPolicies := wcom.PolicyContainer
	wcom.PolicyContainer = map[string]wcom.WalletBizPolicy{}
	t.Cleanup(func() { wcom.PolicyContainer = origPolicies })

	db, err := dbm.NewGoMemDB("pq-wallet-test", "", 0)
	require.NoError(t, err)
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	wallet := &Wallet{
		client:      qm,
		api:         api,
		Password:    "password123",
		SignType:    types.SECP256K1,
		FeeAmount:   100000,
		walletStore: newStore(db),
		accountdb:   account.NewCoinsAccount(cfg),
		CoinType:    bipwallet.TypeBty,
		lastHeader:  &types.Header{Height: 1},
	}
	return wallet, qm, api
}

// pqTestKey returns a deterministic leanSPHINCS key.
func pqTestKey(t *testing.T) crypto.PrivKey {
	t.Helper()
	seed := make([]byte, leansphincs.SeedSize)
	for i := range seed {
		seed[i] = byte(17*i + 3)
	}
	key, err := leansphincs.Driver{}.PrivKeyFromBytes(seed)
	require.NoError(t, err)
	return key
}

// TestProcImportPrivKeySelectsPQCryptoForPQAddress imports a 32-byte leanSPHINCS seed
// with -t 5 while the wallet sign type is secp256k1. The address must be derived from
// the leanSPHINCS public key, and loading the key back by that address must reproduce
// the same address instead of silently deriving another one.
func TestProcImportPrivKeySelectsPQCryptoForPQAddress(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, wallet.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	api.On("GetLastHeader").Return(&types.Header{StateHash: []byte("state")}, nil)
	api.On("StoreGet", mock.Anything).Return(&types.StoreReplyValue{Values: [][]byte{nil}}, nil)

	key := pqTestKey(t)
	got, err := wallet.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "pq-import",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)

	wantAddr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	require.Equal(t, wantAddr, got.Acc.Addr, "address must derive from the leanSPHINCS public key")
	loaded, err := wallet.getPrivKeyByAddr(wantAddr)
	require.NoError(t, err, "stored seed must load back to the same pq-v2 address")
	require.Equal(t, key.Bytes(), loaded.Bytes())
}

// TestCreateNewAccountSelectsPQCryptoForPQAddress creates a pq-v2 account from the
// wallet seed. The stored key must be the one leanSPHINCS expands to the derived address.
func TestCreateNewAccountSelectsPQCryptoForPQAddress(t *testing.T) {
	const (
		mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
		wantSeed = "1f0924d3bd85804e1d354564042de2fc39e511d50d93e723d8b8cde65a1d8fe1"
	)
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	api.On("GetLastHeader").Return(&types.Header{StateHash: []byte("state")}, nil)
	api.On("StoreGet", mock.Anything).Return(&types.StoreReplyValue{Values: [][]byte{nil}}, nil)

	batch := wallet.walletStore.NewBatch(true)
	ok, err := SaveSeedInBatch(wallet.walletStore.GetDB(), mnemonic, wallet.Password, batch)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, batch.Write())

	got, err := wallet.ProcCreateNewAccount(&types.ReqNewAccount{
		Label:     "pq-create",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	driver, err := address.LoadDriver(types.PQAddressID, -1)
	require.NoError(t, err)
	require.NoError(t, driver.ValidateAddr(got.Acc.Addr))

	loaded, err := wallet.getPrivKeyByAddr(got.Acc.Addr)
	require.NoError(t, err, "created pq-v2 account must sign from its own address")
	require.Equal(t, got.Acc.Addr, address.PubKeyToAddr(types.PQAddressID, loaded.PubKey().Bytes()))
	require.Equal(t, wantSeed, hex.EncodeToString(loaded.Bytes()), "CIP-002 4.3.3 seed for account 0")
}

// TestGetPrivkeyBySeedCIP002 pins the CIP-002 section 4.3.3 derivation: BIP-39 seed
// as the root secret, then HKDF-SHA256 with info "C33-PQ-LEANSPHINCS" to S_0. Account
// 0 is the CIP vector; the next account appends its big-endian index to that info.
func TestGetPrivkeyBySeedCIP002(t *testing.T) {
	const (
		mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
		want0    = "1f0924d3bd85804e1d354564042de2fc39e511d50d93e723d8b8cde65a1d8fe1"
		want1    = "3ad447d25e0e3078bcdb1f76830655467365f103dab69d272d91464d658e3d95"
	)
	db, err := dbm.NewGoMemDB("pq-seed-test", "", 0)
	require.NoError(t, err)

	got0, err := GetPrivkeyBySeed(db, mnemonic, 0, int(types.PQCryptoID), bipwallet.TypeBty)
	require.NoError(t, err)
	require.Equal(t, want0, got0)

	got1, err := GetPrivkeyBySeed(db, mnemonic, 0, int(types.PQCryptoID), bipwallet.TypeBty)
	require.NoError(t, err)
	require.Equal(t, want1, got1)
}

// TestGetPrivKeyByAddrRejectsMismatch checks the stored key is verified against the
// requested address. Loading a 32-byte seed with the wrong driver derives another
// pq-v2 address, and that must be an error rather than a silent wrong signer.
func TestGetPrivKeyByAddrRejectsMismatch(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, _ := newPQTestWallet(t, cfg)

	addrKey := pqTestKey(t)
	otherSeed := make([]byte, leansphincs.SeedSize)
	otherSeed[0] = 0xff
	addr := address.PubKeyToAddr(types.PQAddressID, addrKey.PubKey().Bytes())
	encrypted := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), otherSeed)
	require.NoError(t, wallet.walletStore.SetWalletAccount(false, addr, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    addr,
		Label:   "mismatch",
	}))

	_, err := wallet.getPrivKeyByAddr(addr)
	require.ErrorIs(t, err, types.ErrInvalidAddress)
}

// TestPQSendTransactionChargesForPQSignature exercises the sendTransaction entry with a
// pq-v2 address ID and a wallet sign type of secp256k1. The signature type, derived
// sender and fee all have to follow leanSPHINCS.
func TestPQSendTransactionChargesForPQSignature(t *testing.T) {
	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)
	var sent *types.Transaction
	api.On("SendTx", mock.Anything).Run(func(args mock.Arguments) {
		sent = args.Get(0).(*types.Transaction)
	}).Return(&types.Reply{IsOk: true}, nil)

	key := pqTestKey(t)
	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	_, err := wallet.sendTransaction(&types.ReqString{Data: "pq"}, []byte("coins"), key,
		types.PQAddressID, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu")
	require.NoError(t, err)
	require.NotNil(t, sent)
	require.Equal(t, types.EncodeSignID(leansphincs.ID, types.PQAddressID), sent.GetSignature().GetTy())
	require.Equal(t, addr, sent.From())
	require.Len(t, sent.GetSignature().GetSignature(), leansphincs.SigSize)
	required, err := sent.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, sent.GetFee(), required)
}

// TestPQSendToAddressChargesForPQSignature exercises the wallet SendToAddress entry.
func TestPQSendToAddressChargesForPQSignature(t *testing.T) {
	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)
	var sent *types.Transaction
	api.On("SendTx", mock.Anything).Run(func(args mock.Arguments) {
		sent = args.Get(0).(*types.Transaction)
	}).Return(&types.Reply{IsOk: true}, nil)

	key := pqTestKey(t)
	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	_, err := wallet.SendToAddress(key, types.PQAddressID, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu",
		1000, "pq", false, "")
	require.NoError(t, err)
	require.NotNil(t, sent)
	require.Equal(t, types.EncodeSignID(leansphincs.ID, types.PQAddressID), sent.GetSignature().GetTy())
	require.Equal(t, addr, sent.From())
	require.Len(t, sent.GetSignature().GetSignature(), leansphincs.SigSize)
	required, err := sent.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, sent.GetFee(), required)
}

// TestProcSendToAddressResolvesPQFromAddress exercises the RPC entry: the sender's
// address format has to select both the signing driver and the address ID.
func TestProcSendToAddressResolvesPQFromAddress(t *testing.T) {
	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, wallet.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))

	key := pqTestKey(t)
	from := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	encrypted := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), key.Bytes())
	require.NoError(t, wallet.walletStore.SetWalletAccount(false, from, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    from,
		Label:   "pq-send",
	}))
	api.On("GetLastHeader").Return(&types.Header{StateHash: []byte("state")}, nil)
	accountValue := types.Encode(&types.Account{Addr: from, Balance: 10000000})
	api.On("StoreGet", mock.Anything).Return(&types.StoreReplyValue{Values: [][]byte{accountValue}}, nil)
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)
	var sent *types.Transaction
	api.On("SendTx", mock.Anything).Run(func(args mock.Arguments) {
		sent = args.Get(0).(*types.Transaction)
	}).Return(&types.Reply{IsOk: true}, nil)

	_, err := wallet.ProcSendToAddress(&types.ReqWalletSendToAddress{
		From:   from,
		To:     "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu",
		Amount: 1000,
		Note:   "pq",
	})
	require.NoError(t, err)
	require.NotNil(t, sent)
	require.Equal(t, types.EncodeSignID(leansphincs.ID, types.PQAddressID), sent.GetSignature().GetTy())
	require.Equal(t, from, sent.From())
}

// TestPQSignRawTxByAddressChargesForPQSignature exercises the Addr branch of
// ProcSignRawTx with a pq-v2 account.
func TestPQSignRawTxByAddressChargesForPQSignature(t *testing.T) {
	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, wallet.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)

	key := pqTestKey(t)
	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	encrypted := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), key.Bytes())
	require.NoError(t, wallet.walletStore.SetWalletAccount(false, addr, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    addr,
		Label:   "pq-sign",
	}))

	unsigned := &types.Transaction{Execer: []byte("coins"), Payload: []byte("pq raw addr")}
	signedHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
		Addr:   addr,
		TxHex:  hex.EncodeToString(types.Encode(unsigned)),
		Expire: "0",
	})
	require.NoError(t, err)
	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signed types.Transaction
	require.NoError(t, types.Decode(raw, &signed))
	require.Equal(t, types.EncodeSignID(leansphincs.ID, types.PQAddressID), signed.GetSignature().GetTy())
	require.Equal(t, addr, signed.From())
	require.Len(t, signed.GetSignature().GetSignature(), leansphincs.SigSize)
	required, err := signed.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, signed.GetFee(), required)
}

// TestProcMergeBalanceSignsPQAccount exercises per-account crypto selection in
// ProcMergeBalance while the wallet-wide sign type is secp256k1.
func TestProcMergeBalanceSignsPQAccount(t *testing.T) {
	const (
		balance   = int64(10000000)
		properFee = int64(100000)
	)
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, qm, api := newPQTestWallet(t, cfg)
	require.NoError(t, wallet.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))

	key := pqTestKey(t)
	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	encrypted := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), key.Bytes())
	require.NoError(t, wallet.walletStore.SetWalletAccount(false, addr, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    addr,
		Label:   "pq-merge",
	}))
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)
	api.On("GetLastHeader").Return(&types.Header{StateHash: []byte("state")}, nil)
	accountValue := types.Encode(&types.Account{Addr: addr, Balance: balance})
	api.On("StoreGet", mock.Anything).Return(&types.StoreReplyValue{Values: [][]byte{accountValue}}, nil)

	var sent *types.Transaction
	qm.On("NewMessage", "mempool", int64(types.EventTx), mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*types.Transaction) }).
		Return(&queue.Message{})
	qm.On("Send", mock.Anything, true).Return(nil)
	qm.On("Wait", mock.Anything).Return(&queue.Message{Data: &types.Reply{IsOk: true}}, nil)

	reply, err := wallet.ProcMergeBalance(&types.ReqWalletMergeBalance{To: "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu"})
	require.NoError(t, err)
	require.Len(t, reply.Hashes, 1)
	require.NotNil(t, sent)
	require.Equal(t, types.EncodeSignID(leansphincs.ID, types.PQAddressID), sent.GetSignature().GetTy())
	require.Equal(t, addr, sent.From())
	require.Len(t, sent.GetSignature().GetSignature(), leansphincs.SigSize)
	required, err := sent.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, sent.GetFee(), required)
}
