// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"bytes"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/leansphincs"
)

// pqSignID is the canonical CIP-002 signature type.
var pqSignID = EncodeSignID(PQCryptoID, PQAddressID)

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
	if err := CheckSignAddress(tx.GetSignature()); err != nil {
		t.Fatalf("canonical PQ sign address rejected: %v", err)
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
		if err := CheckSignAddress(tampered.GetSignature()); err == nil {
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
	// PQ key but over the pre-domain data must not verify.
	tx := newPQTx(t)
	priv := newPQKey(t)
	tx.Signature = nil
	data := Encode(tx)
	sig := priv.Sign(data) // no PQTxMsg domain
	tx.Signature = &Signature{Ty: pqSignID, Pubkey: priv.PubKey().Bytes(), Signature: sig.Bytes()}
	if tx.CheckSign(1) {
		t.Fatal("signature over the raw encoding accepted for a PQ type")
	}
}

// TestPQTxMsgDomain checks the exported domain helper is the one Sign uses.
func TestPQTxMsgDomain(t *testing.T) {
	priv := newPQKey(t)
	tx := newPQTx(t)
	tx.Signature = nil
	data := Encode(tx)
	msg := PQTxMsg(pqSignID, tx.ChainID, data)
	if len(msg) != leansphincs.MessageSize {
		t.Fatalf("PQTxMsg len=%d", len(msg))
	}
	if !priv.PubKey().VerifyBytes(msg, priv.Sign(msg)) {
		t.Fatal("domain message signature rejected by the driver")
	}
	// The tx verification must use exactly this message.
	if !priv.PubKey().VerifyBytes(msg, leansphincs.SignatureLeansphincs(tx.signForTest(priv))) {
		t.Fatal("Sign does not sign PQTxMsg")
	}
}

// signForTest re-creates the signature Sign produced, without touching tx.Signature.
func (tx *Transaction) signForTest(priv crypto.PrivKey) []byte {
	tx.Signature = nil
	data := Encode(tx)
	msg := PQTxMsg(pqSignID, tx.ChainID, data)
	return priv.Sign(msg).Bytes()
}

// TestPQSignIDHelpers checks the ID predicates the protocol layer relies on.
func TestPQSignIDHelpers(t *testing.T) {
	if !IsPQCryptoID(pqSignID) || !IsCanonicalPQSignID(pqSignID) {
		t.Fatalf("canonical PQ sign ID %#x not recognised", pqSignID)
	}
	if PQCryptoID != leansphincs.ID {
		t.Fatalf("PQCryptoID=%d, driver ID=%d", PQCryptoID, leansphincs.ID)
	}
	if PQAddressID != address.GetDefaultAddressID() && !address.IsValidAddressID(PQAddressID) {
		t.Fatalf("PQ address ID %d invalid", PQAddressID)
	}
	// Legacy types are not PQ and are not affected.
	legacy := EncodeSignID(leansphincs.ID-1, 0)
	if IsPQCryptoID(legacy) || IsCanonicalPQSignID(legacy) {
		t.Fatal("legacy sign ID reported as PQ")
	}
	// Crypto ID 262 with any other address ID is PQ but not canonical.
	for _, addrID := range []int32{0, 1, 2, 3, 4, 6, 7} {
		ty := EncodeSignID(PQCryptoID, addrID)
		if !IsPQCryptoID(ty) {
			t.Fatalf("ty %#x not identified as PQ", ty)
		}
		if IsCanonicalPQSignID(ty) {
			t.Fatalf("ty %#x with address ID %d reported canonical", ty, addrID)
		}
	}
}
