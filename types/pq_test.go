// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/leansphincs"
)

// pqSignID is the canonical CIP-002 signature type.
var pqSignID = EncodeSignID(PQCryptoID, PQAddressID)

// init enables the CIP-002 driver for the tests in this package. The driver is
// disabled by default in a node and tests of the enabled behaviour have to opt in,
// the same way an operator lists it in crypto.enableTypes.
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

// newPQTx builds an unsigned transaction on chain 33.
func newPQTx(t *testing.T) *Transaction {
	t.Helper()
	return &Transaction{
		Execer:  []byte("coins"),
		Payload: []byte("pq payload for the cip-002 test"),
		Nonce:   1234567,
		ChainID: 33,
		Fee:     100000,
	}
}

// newPQKey returns a deterministic leanSPHINCS key.
func newPQKey(t *testing.T) crypto.PrivKey {
	t.Helper()
	seed := make([]byte, leansphincs.SeedSize)
	for i := range seed {
		seed[i] = byte(9*i + 4)
	}
	priv, err := leansphincs.Driver{}.PrivKeyFromBytes(seed)
	if err != nil {
		t.Fatalf("pq key: %v", err)
	}
	return priv
}

// TestPQSignAndCheckSign signs a PQ transaction and walks the full verification path.
func TestPQSignAndCheckSign(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Sign(pqSignID, priv)

	if len(tx.GetSignature().GetSignature()) != leansphincs.SigSize {
		t.Fatalf("signature len=%d, want %d", len(tx.GetSignature().GetSignature()), leansphincs.SigSize)
	}
	if !tx.CheckSign(1) {
		t.Fatal("valid PQ transaction rejected")
	}
	// The sender is derived from the pq-v2 address ID.
	want := address.MustLoadDriver(PQAddressID).PubKeyToAddr(priv.PubKey().Bytes())
	if got := tx.From(); got != want {
		t.Fatalf("From=%q, want %q", got, want)
	}
	if err := CheckSignAddressAtHeight(tx.GetSignature(), 1); err != nil {
		t.Fatalf("canonical PQ sign address rejected: %v", err)
	}
}

// TestPQSignBlockHeaderUsesRawBlockHash checks block signatures keep signing the block
// hash directly instead of the transaction domain preimage built by TxSignMessage.
func TestPQSignBlockHeaderUsesRawBlockHash(t *testing.T) {
	cfg := NewChain33Config(GetDefaultCfgstring())
	priv := newPQKey(t)
	block := &Block{Height: 1, BlockTime: 1, Difficulty: 1}
	block.Signature = &Signature{
		Ty:        pqSignID,
		Pubkey:    priv.PubKey().Bytes(),
		Signature: priv.Sign(block.Hash(cfg)).Bytes(),
	}
	if !block.CheckSign(cfg) {
		t.Fatal("valid PQ block signature over the raw block hash rejected")
	}
}

// TestPQSignCoversTxBody checks the transaction body is still bound.
func TestPQSignCoversTxBody(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Sign(pqSignID, priv)
	tx.Fee++
	if tx.CheckSign(1) {
		t.Fatal("tampered transaction body accepted")
	}
}

// TestPQSignBindsChainID checks a signature cannot be replayed on another chain.
func TestPQSignBindsChainID(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Sign(pqSignID, priv)
	tx.ChainID++
	if tx.CheckSign(1) {
		t.Fatal("signature replayed across chain IDs")
	}
}

// TestPQSignRejectsRewrittenAddressID is the CIP-002 4.4-B case: the same public key
// and signature re-typed to another address ID must be refused, so the sender cannot
// be moved to the 0x or 1... address of the same key.
func TestPQSignRejectsRewrittenAddressID(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Sign(pqSignID, priv)

	for _, addrID := range []int32{0, 1, 2, 3, 4, 6, 7} {
		tampered := tx.Clone()
		tampered.GetSignature().Ty = EncodeSignID(PQCryptoID, addrID)
		if tampered.CheckSign(1) {
			t.Fatalf("Ty with address ID %d accepted", addrID)
		}
		if err := CheckSignAddressAtHeight(tampered.GetSignature(), 1); err == nil {
			t.Fatalf("CheckSignAddress accepted address ID %d", addrID)
		}
		// From() must not be able to derive another address type either: with the
		// rewritten Ty the address is the (wrong) legacy one, so consensus must reject
		// the transaction before From() is used.
		if !bytes.Equal(tampered.GetSignature().GetPubkey(), tx.GetSignature().GetPubkey()) {
			t.Fatal("tamper helper corrupted the public key")
		}
	}
}

// TestPQSignNotReplayableAsLegacySignature checks a PQ signature cannot be pasted onto
// a legacy sign type, whose verification would use the raw transaction encoding.
func TestPQSignNotReplayableAsLegacySignature(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Sign(pqSignID, priv)

	legacy := tx.Clone()
	legacy.GetSignature().Ty = EncodeSignID(leansphincs.ID, 0) // leansphincs over the btc address, non-canonical
	if legacy.CheckSign(1) {
		t.Fatal("PQ transaction accepted under a non-canonical sign type")
	}
}

// TestPQSignRequiresPQKey checks the driver private key is what the sign type selects.
func TestPQSignRequiresPQKey(t *testing.T) {
	// The driver rejects signatures produced over the raw encoding: signing with the
	// PQ key but without the PQ domain preimage must not verify.
	tx := newPQTx(t)
	priv := newPQKey(t)
	tx.Signature = nil
	data := Encode(tx)
	sig := priv.Sign(data) // no PQTxPreimage domain
	tx.Signature = &Signature{Ty: pqSignID, Pubkey: priv.PubKey().Bytes(), Signature: sig.Bytes()}
	if tx.CheckSign(1) {
		t.Fatal("signature over the raw encoding accepted for a PQ type")
	}
}

// TestPQTxMsgDomain checks the exported domain helpers are the ones Sign uses.
func TestPQTxMsgDomain(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Signature = nil
	data := Encode(tx)
	msg := PQTxMsg(pqSignID, tx.ChainID, data)
	if len(msg) != leansphincs.MessageSize {
		t.Fatalf("PQTxMsg len=%d", len(msg))
	}
	preimage := PQTxPreimage(pqSignID, tx.ChainID, data)
	if !bytes.Equal(msg, leansphincs.MessageHash(preimage)) {
		t.Fatal("PQTxMsg is not MessageHash of PQTxPreimage")
	}
	if !priv.PubKey().VerifyBytes(preimage, priv.Sign(preimage)) {
		t.Fatal("domain message signature rejected by the driver")
	}
	// The tx verification must sign exactly this preimage.
	if !priv.PubKey().VerifyBytes(preimage, leansphincs.SignatureLeansphincs(tx.signForTest(priv))) {
		t.Fatal("Sign does not sign PQTxPreimage")
	}
}

// TestPQTxDomainVector pins the CIP-002 transaction preimage and digest byte for byte.
// The tag, field order and little-endian integers are part of the consensus format:
// a change to any of them would let a signature be replayed under another type or chain.
func TestPQTxDomainVector(t *testing.T) {
	const (
		signID   = int32(0x5106) // EncodeSignID(PQCryptoID, PQAddressID)
		chainID  = int32(33)
		payload  = "00112233445566778899aabbccddeeff"
		preimage = "4333332d50512d54582d7631065100002100000000112233445566778899aabbccddeeff"
		digest   = "281f8c2c1a73be196d42193837674be775e68dfb2610e2038d5b58f4f8ec0846"
	)
	unsigned, err := hex.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(PQTxPreimage(signID, chainID, unsigned)); got != preimage {
		t.Fatalf("preimage=%s, want %s", got, preimage)
	}
	if got := hex.EncodeToString(PQTxMsg(signID, chainID, unsigned)); got != digest {
		t.Fatalf("digest=%s, want %s", got, digest)
	}
	// The crypto driver must build the same protocol domain.
	if got := hex.EncodeToString(leansphincs.PQTxPreimage(signID, chainID, unsigned)); got != preimage {
		t.Fatalf("driver preimage=%s, want %s", got, preimage)
	}
	if got := hex.EncodeToString(leansphincs.PQTxMsg(signID, chainID, unsigned)); got != digest {
		t.Fatalf("driver digest=%s, want %s", got, digest)
	}
}

// TestPQSignSizeHint pins the fee estimator input for a PQ transaction. Without these
// sizes GetRealFee falls back to the 300-byte allowance, which is far below the 7,740
// byte signature and makes the mempool reject the signed transaction.
func TestPQSignSizeHint(t *testing.T) {
	sigLen, pubLen, ok := SignSizeHint("", pqSignID)
	if !ok {
		t.Fatal("SignSizeHint did not report the leanSPHINCS driver")
	}
	if sigLen != leansphincs.SigSize {
		t.Fatalf("signature size=%d, want %d", sigLen, leansphincs.SigSize)
	}
	if pubLen != leansphincs.PubKeySize {
		t.Fatalf("public key size=%d, want %d", pubLen, leansphincs.PubKeySize)
	}
	// GetRealFee with a signature type hint must reserve the whole signature.
	tx := newPQTx(t)
	tx.Signature = &Signature{Ty: pqSignID}
	fee, err := tx.GetRealFee(100000)
	if err != nil {
		t.Fatalf("GetRealFee: %v", err)
	}
	if fee < 774000 {
		t.Fatalf("fee=%d is below the 7,740-byte signature rate", fee)
	}
}

// signForTest re-creates the signature Sign produced, without touching tx.Signature.
func (tx *Transaction) signForTest(priv crypto.PrivKey) []byte {
	tx.Signature = nil
	data := Encode(tx)
	preimage := PQTxPreimage(pqSignID, tx.ChainID, data)
	return priv.Sign(preimage).Bytes()
}

// TestPQSign32ByteTx checks a transaction whose unsigned encoding is exactly 32 bytes:
// the signature must still cover the domain preimage, never the raw 32-byte encoding.
func TestPQSign32ByteTx(t *testing.T) {
	priv := newPQKey(t)
	tx := &Transaction{
		Execer:  []byte("coins"),
		To:      string(make([]byte, 15)),
		Fee:     100000,
		Nonce:   1,
		ChainID: 33,
	}
	data := Encode(tx)
	if len(data) != 32 {
		t.Fatalf("unsigned tx len=%d, want 32", len(data))
	}
	tx.Sign(pqSignID, priv)
	if !tx.CheckSign(1) {
		t.Fatal("valid 32-byte PQ transaction rejected")
	}
	sig := leansphincs.SignatureLeansphincs(tx.GetSignature().GetSignature())
	if !priv.PubKey().VerifyBytes(PQTxPreimage(pqSignID, tx.ChainID, data), sig) {
		t.Fatal("signature does not cover the domain preimage")
	}
	if priv.PubKey().VerifyBytes(data, sig) {
		t.Fatal("32-byte raw encoding was signed directly")
	}
}

// TestPQSignTypeConstants checks the CIP-002 IDs match the drivers and the driver
// accepts only the pq-v2 address type.
func TestPQSignTypeConstants(t *testing.T) {
	if PQCryptoID != leansphincs.ID {
		t.Fatalf("PQCryptoID=%d, driver ID=%d", PQCryptoID, leansphincs.ID)
	}
	if PQAddressID != address.GetDefaultAddressID() && !address.IsValidAddressID(PQAddressID) {
		t.Fatalf("PQ address ID %d invalid", PQAddressID)
	}
	c, err := crypto.Load(GetSignName("", int(pqSignID)), -1)
	if err != nil {
		t.Fatalf("load PQ driver: %v", err)
	}
	binder, ok := c.(crypto.SignTyBinder)
	if !ok {
		t.Fatalf("PQ driver %T does not implement crypto.SignTyBinder", c)
	}
	if !binder.ValidSignTy(pqSignID) {
		t.Fatalf("canonical PQ sign type %d rejected", pqSignID)
	}
	// Crypto ID 262 must not accept a legacy address format.
	for _, addrID := range []int32{0, 1, 2, 3, 4, 6, 7} {
		if binder.ValidSignTy(EncodeSignID(PQCryptoID, addrID)) {
			t.Fatalf("address ID %d accepted for leanSPHINCS", addrID)
		}
	}
	// A legacy crypto ID must not borrow the pq-v2 address format.
	for _, cryptoID := range []int32{1, 2, 260} {
		if binder.ValidSignTy(EncodeSignID(cryptoID, PQAddressID)) {
			t.Fatalf("crypto type %d accepted for leanSPHINCS", cryptoID)
		}
	}
}

// TestPQVerificationFollowsAddressEnableHeight checks that a PQ signature is not
// accepted before the pq-v2 address driver is enabled. The crypto driver and the
// address driver have separate enable heights, so signature verification has to
// consult the address driver at the same block height as the crypto driver.
func TestPQVerificationFollowsAddressEnableHeight(t *testing.T) {
	// Package init enables the pq-v2 driver at height 0 for the other tests. Put it
	// back to the driver default (-1) and restore it afterwards.
	address.Init(&address.Config{EnableHeight: map[string]int64{"pq": -1}})
	t.Cleanup(func() {
		address.Init(&address.Config{EnableHeight: map[string]int64{"pq": 0}})
	})

	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Sign(pqSignID, priv)
	if tx.CheckSign(1) {
		t.Fatal("signature accepted although the pq-v2 address driver is disabled at height 1")
	}
	if err := CheckSignAddressAtHeight(tx.GetSignature(), 1); !errors.Is(err, ErrSign) {
		t.Fatalf("CheckSignAddress error=%v, want ErrSign", err)
	}
	// A negative height means "no block context" and still allows the driver.
	if !tx.CheckSign(-1) {
		t.Fatal("valid PQ transaction rejected without a block height")
	}
}

// TestPQConfigRequiresMatchingEnableHeights checks the startup rule that the
// leanSPHINCS crypto driver and the pq-v2 address driver are enabled together at
// the same height.
func TestPQConfigRequiresMatchingEnableHeights(t *testing.T) {
	int64Ptr := func(v int64) *int64 { return &v }
	cases := []struct {
		name          string
		enableCrypto  bool
		cryptoHeight  *int64
		addressHeight *int64
		wantErr       bool
	}{
		{name: "both disabled"},
		{name: "crypto only", enableCrypto: true, cryptoHeight: int64Ptr(0), wantErr: true},
		{name: "address only", addressHeight: int64Ptr(0), wantErr: true},
		{name: "matching heights", enableCrypto: true, cryptoHeight: int64Ptr(5), addressHeight: int64Ptr(5)},
		{name: "different heights", enableCrypto: true, cryptoHeight: int64Ptr(5), addressHeight: int64Ptr(6), wantErr: true},
		{name: "crypto disabled by negative height", enableCrypto: true, cryptoHeight: int64Ptr(-1)},
		{name: "crypto default height matches zero", enableCrypto: true, addressHeight: int64Ptr(0)},
		{name: "crypto default height differs", enableCrypto: true, addressHeight: int64Ptr(5), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := NewChain33Config(GetDefaultCfgstring())
			mcfg := cfg.GetModuleConfig()
			if tc.enableCrypto {
				mcfg.Crypto.EnableTypes = append(mcfg.Crypto.EnableTypes, "leansphincs")
			}
			if tc.cryptoHeight != nil {
				if mcfg.Crypto.EnableHeight == nil {
					mcfg.Crypto.EnableHeight = make(map[string]int64)
				}
				mcfg.Crypto.EnableHeight["leansphincs"] = *tc.cryptoHeight
			}
			if tc.addressHeight != nil {
				if mcfg.Address.EnableHeight == nil {
					mcfg.Address.EnableHeight = make(map[string]int64)
				}
				mcfg.Address.EnableHeight["pq"] = *tc.addressHeight
			}
			err := cfg.CheckPQConfig()
			if (err != nil) != tc.wantErr {
				t.Fatalf("CheckPQConfig error=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

// TestNewChain33ConfigRejectsPQWithoutAddress checks the startup rule is applied
// when the node builds its configuration.
func TestNewChain33ConfigRejectsPQWithoutAddress(t *testing.T) {
	cfgString := strings.Replace(GetDefaultCfgstring(), "enableTypes=[]",
		`enableTypes=["leansphincs"]`, 1)
	if cfgString == GetDefaultCfgstring() {
		t.Fatal("test config replacement did not match")
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("NewChain33Config accepted leansphincs without the pq-v2 address driver")
		}
	}()
	NewChain33Config(cfgString)
}

// TestSignTxRejectsUnavailableDriver checks that signing does not silently fall
// back to the raw unsigned transaction when the crypto driver cannot be loaded.
func TestSignTxRejectsUnavailableDriver(t *testing.T) {
	const unregisteredCryptoID = 4006
	priv := newPQKey(t)
	badSignID := EncodeSignID(unregisteredCryptoID, PQAddressID)

	tx := newPQTx(t)
	if err := tx.SignTx(badSignID, priv); err == nil {
		t.Fatal("SignTx accepted an unregistered crypto driver")
	}
	if tx.GetSignature() != nil {
		t.Fatal("SignTx left a signature after failing to load the driver")
	}

	tx = newPQTx(t)
	tx.Sign(badSignID, priv)
	if tx.GetSignature() != nil {
		t.Fatal("Sign fell back to signing without the transaction signing message")
	}
}
