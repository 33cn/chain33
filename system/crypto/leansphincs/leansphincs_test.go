// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/address/pq"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	spx "github.com/33cn/chain33/system/crypto/leansphincs/leansphincs"
)

// testMsg is the 32-byte message the driver signs in these tests.
func testMsg() []byte {
	m := make([]byte, leansphincs.MessageSize)
	for i := range m {
		m[i] = byte(13*i + 1)
	}
	return m
}

// TestDriverRegistered checks the driver is reachable by name and by ID 262.
func TestDriverRegistered(t *testing.T) {
	if got := crypto.GetType(leansphincs.Name); got != leansphincs.ID {
		t.Fatalf("GetType(%q)=%d, want %d", leansphincs.Name, got, leansphincs.ID)
	}
	if got := crypto.GetName(leansphincs.ID); got != leansphincs.Name {
		t.Fatalf("GetName(%d)=%q, want %q", leansphincs.ID, got, leansphincs.Name)
	}
	// Stage A changes the accepted transaction set, so the driver is disabled
	// unless the node configuration explicitly enables it.
	if _, err := crypto.Load(leansphincs.Name, 0); !errors.Is(err, crypto.ErrDriverNotEnable) {
		t.Fatalf("default load error=%v, want ErrDriverNotEnable", err)
	}
	crypto.Init(&crypto.Config{EnableTypes: []string{leansphincs.Name}}, nil)
	t.Cleanup(func() {
		// Restore the default-disabled state so -count=2 starts from the same registry
		// state as the first run. A non-empty list matching no driver resets every
		// driver's enable flag to false.
		crypto.Init(&crypto.Config{EnableTypes: []string{"__restore_disabled__"}}, nil)
	})
	if _, err := crypto.Load(leansphincs.Name, 0); err != nil {
		t.Fatalf("enabled driver load: %v", err)
	}
	c, err := crypto.Load(leansphincs.Name, -1)
	if err != nil {
		t.Fatalf("load driver for size report: %v", err)
	}
	reporter, ok := c.(crypto.SignSizeReporter)
	if !ok {
		t.Fatal("leansphincs driver does not implement crypto.SignSizeReporter")
	}
	if sigLen, pubLen := reporter.SignatureSize(), reporter.PubkeySize(); sigLen != leansphincs.SigSize || pubLen != leansphincs.PubKeySize {
		t.Fatalf("size report=(%d,%d), want (%d,%d)", sigLen, pubLen, leansphincs.SigSize, leansphincs.PubKeySize)
	}
	// crypto IDs must fit the 12-bit field the sign ID layout reserves.
	if leansphincs.ID > crypto.MaxManualTypeID {
		t.Fatalf("crypto ID %d does not fit the sign ID field", leansphincs.ID)
	}
}

// TestDriverKeyLifecycle checks gen, import, export, sign and verify through the interface.
func TestDriverKeyLifecycle(t *testing.T) {
	drv := leansphincs.Driver{}
	priv, err := drv.GenKey()
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	if len(priv.Bytes()) != leansphincs.SeedSize {
		t.Fatalf("priv key len=%d, want %d", len(priv.Bytes()), leansphincs.SeedSize)
	}
	if s, ok := priv.(interface{ String() string }); !ok || s.String() != "PrivKeyLeansphincs{*****}" {
		t.Fatalf("priv key String must not leak the seed, got %v", priv)
	}

	// Round trip through PrivKeyFromBytes must preserve the key.
	priv2, err := drv.PrivKeyFromBytes(priv.Bytes())
	if err != nil {
		t.Fatalf("priv from bytes: %v", err)
	}
	if !priv.Equals(priv2) {
		t.Fatal("priv key round trip mismatch")
	}

	pub := priv.PubKey()
	if len(pub.Bytes()) != leansphincs.PubKeySize {
		t.Fatalf("pub key len=%d, want %d", len(pub.Bytes()), leansphincs.PubKeySize)
	}
	pub2, err := drv.PubKeyFromBytes(pub.Bytes())
	if err != nil {
		t.Fatalf("pub from bytes: %v", err)
	}
	if !pub.Equals(pub2) {
		t.Fatal("pub key round trip mismatch")
	}
	if pub.KeyString() == "" {
		t.Fatal("empty KeyString")
	}

	msg := testMsg()
	sig := priv.Sign(msg)
	if len(sig.Bytes()) != leansphincs.SigSize {
		t.Fatalf("sig len=%d, want %d", len(sig.Bytes()), leansphincs.SigSize)
	}
	if !pub.VerifyBytes(msg, sig) {
		t.Fatal("valid signature rejected")
	}
	if err := drv.Validate(msg, pub.Bytes(), sig.Bytes()); err != nil {
		t.Fatalf("validate: %v", err)
	}

	// A signature under another key must not verify.
	other, err := drv.GenKey()
	if err != nil {
		t.Fatalf("gen other key: %v", err)
	}
	if other.PubKey().VerifyBytes(msg, sig) {
		t.Fatal("signature accepted under a different key")
	}

	sig2, err := drv.SignatureFromBytes(sig.Bytes())
	if err != nil {
		t.Fatalf("signature from bytes: %v", err)
	}
	if !sig.Equals(sig2) {
		t.Fatal("signature round trip mismatch")
	}
	if sig.IsZero() {
		t.Fatal("signature reported as zero")
	}
	if sig.String() == "" {
		t.Fatal("empty signature String")
	}
}

// TestDriverRejectsBadLengths checks the length gates of the driver.
func TestDriverRejectsBadLengths(t *testing.T) {
	drv := leansphincs.Driver{}
	for _, n := range []int{0, 1, leansphincs.SeedSize - 1, leansphincs.SeedSize + 1} {
		if _, err := drv.PrivKeyFromBytes(make([]byte, n)); err == nil {
			t.Fatalf("priv key of %d bytes accepted", n)
		}
	}
	for _, n := range []int{0, 1, leansphincs.PubKeySize - 1, leansphincs.PubKeySize + 1} {
		if _, err := drv.PubKeyFromBytes(make([]byte, n)); err == nil {
			t.Fatalf("pub key of %d bytes accepted", n)
		}
	}
	for _, n := range []int{0, 1, leansphincs.SigSize - 1, leansphincs.SigSize + 1} {
		if _, err := drv.SignatureFromBytes(make([]byte, n)); err == nil {
			t.Fatalf("signature of %d bytes accepted", n)
		}
	}
}

// TestVerifyRejectsForeignSignature checks VerifyBytes does not accept another algorithm's signature.
func TestVerifyRejectsForeignSignature(t *testing.T) {
	drv := leansphincs.Driver{}
	priv, err := drv.GenKey()
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	pub := priv.PubKey()
	if pub.VerifyBytes(testMsg(), crypto.Signature(nil)) {
		t.Fatal("nil signature accepted")
	}
	// A 7,740-byte zero signature is never valid.
	if pub.VerifyBytes(testMsg(), leansphincs.SignatureLeansphincs(make([]byte, leansphincs.SigSize))) {
		t.Fatal("zero signature accepted")
	}
}

// TestMessageHash checks the driver hashes its input regardless of length.
func TestMessageHash(t *testing.T) {
	msg := testMsg()
	got := leansphincs.MessageHash(msg)
	if len(got) != leansphincs.MessageSize {
		t.Fatalf("hashed message len=%d", len(got))
	}
	want := spx.Keccak256(msg)
	if !bytes.Equal(got, want[:]) {
		t.Fatalf("32-byte message must be keccak256-hashed, got %x", got)
	}
	if bytes.Equal(got, msg) {
		t.Fatal("a 32-byte message must not pass through unchanged")
	}
	long := append(append([]byte{}, msg...), 0x01)
	gotLong := leansphincs.MessageHash(long)
	if len(gotLong) != leansphincs.MessageSize {
		t.Fatalf("hashed message len=%d", len(gotLong))
	}
	wantLong := spx.Keccak256(long)
	if !bytes.Equal(gotLong, wantLong[:]) {
		t.Fatalf("33-byte message must be keccak256-hashed, got %x", gotLong)
	}
	if !bytes.Equal(gotLong, leansphincs.MessageHash(long)) {
		t.Fatal("message hash is not deterministic")
	}
}

// TestPQTxMsgDomain checks the CIP-002 signature domain binds Ty and chainID.
func TestPQTxMsgDomain(t *testing.T) {
	tx := []byte("unsigned transaction")
	msg := leansphincs.PQTxMsg(0x5106, 33, tx)
	if len(msg) != leansphincs.MessageSize {
		t.Fatalf("PQTxMsg len=%d, want %d", len(msg), leansphincs.MessageSize)
	}
	// Deterministic.
	if !bytes.Equal(msg, leansphincs.PQTxMsg(0x5106, 33, tx)) {
		t.Fatal("PQTxMsg is not deterministic")
	}
	// Different address type, chain ID or body must all give a different message.
	if bytes.Equal(msg, leansphincs.PQTxMsg(0x2106, 33, tx)) {
		t.Fatal("Ty is not bound into the message")
	}
	if bytes.Equal(msg, leansphincs.PQTxMsg(0x5106, 34, tx)) {
		t.Fatal("chainID is not bound into the message")
	}
	if bytes.Equal(msg, leansphincs.PQTxMsg(0x5106, 33, []byte("other"))) {
		t.Fatal("transaction body is not bound into the message")
	}
	preimage := leansphincs.PQTxPreimage(0x5106, 33, tx)
	if !bytes.Equal(msg, leansphincs.MessageHash(preimage)) {
		t.Fatal("PQTxMsg is not MessageHash of PQTxPreimage")
	}
}

// TestTxSignMessage checks the driver builds the CIP-002 preimage for the generic
// transaction-signing hook.
func TestTxSignMessage(t *testing.T) {
	var builder crypto.TxSignMessageBuilder = leansphincs.Driver{}
	ctx := crypto.TxSignContext{Ty: leansphincs.ID | (5 << 12), ChainID: 33}
	msg := []byte("unsigned transaction")
	got := builder.TxSignMessage(ctx, msg)
	if !bytes.Equal(got, leansphincs.PQTxPreimage(ctx.Ty, ctx.ChainID, msg)) {
		t.Fatal("TxSignMessage is not the CIP-002 preimage")
	}
	if !bytes.Equal(leansphincs.MessageHash(got), leansphincs.PQTxMsg(ctx.Ty, ctx.ChainID, msg)) {
		t.Fatal("MessageHash(TxSignMessage) is not PQTxMsg")
	}
	if bytes.Equal(got, msg) {
		t.Fatal("transaction message was not domain separated")
	}
	if bytes.Equal(got, builder.TxSignMessage(crypto.TxSignContext{Ty: ctx.Ty, ChainID: 34}, msg)) {
		t.Fatal("chainID is not bound into the transaction preimage")
	}
	if bytes.Equal(got, builder.TxSignMessage(crypto.TxSignContext{Ty: leansphincs.ID | (1 << 12), ChainID: 33}, msg)) {
		t.Fatal("Ty is not bound into the transaction preimage")
	}
}

// TestValidSignTy checks the driver only accepts the canonical CIP-002 signature type.
func TestValidSignTy(t *testing.T) {
	var binder crypto.SignTyBinder = leansphincs.Driver{}
	canonical := int32(pq.AddressID<<leansphincs.SignTyAddressIDOffset) | leansphincs.ID
	if !binder.ValidSignTy(canonical) {
		t.Fatalf("canonical type %d rejected", canonical)
	}
	for _, id := range []int32{0, 1, 2, 3, 4, 6, 7} {
		if binder.ValidSignTy((id << leansphincs.SignTyAddressIDOffset) | leansphincs.ID) {
			t.Fatalf("address ID %d accepted for leanSPHINCS", id)
		}
	}
	for _, id := range []int32{0, 1, 2, 260} {
		if binder.ValidSignTy((pq.AddressID << leansphincs.SignTyAddressIDOffset) | id) {
			t.Fatalf("crypto type %d accepted for leanSPHINCS", id)
		}
	}
}

// TestSignThroughPQTxMsg signs the canonical PQ preimage and verifies it end to end.
func TestSignThroughPQTxMsg(t *testing.T) {
	drv := leansphincs.Driver{}
	priv, err := drv.GenKey()
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	preimage := leansphincs.PQTxPreimage(leansphincs.ID|(5<<12), 33, []byte("unsigned tx body"))
	sig := priv.Sign(preimage)
	if !priv.PubKey().VerifyBytes(preimage, sig) {
		t.Fatal("PQ message signature rejected")
	}
	if err := drv.Validate(preimage, priv.PubKey().Bytes(), sig.Bytes()); err != nil {
		t.Fatalf("validate PQ message: %v", err)
	}
	// Replaying the same signature on another chain must fail.
	if priv.PubKey().VerifyBytes(leansphincs.PQTxPreimage(leansphincs.ID|(5<<12), 34, []byte("unsigned tx body")), sig) {
		t.Fatal("signature replayed across chains")
	}
}

// TestConcurrentSign shares one cached signer across goroutines: the expanded key is
// read-only, so signing must be race free. Run with -race to check that claim.
func TestConcurrentSign(t *testing.T) {
	drv := leansphincs.Driver{}
	priv, err := drv.PrivKeyFromBytes(make([]byte, leansphincs.SeedSize))
	if err != nil {
		t.Fatalf("priv from bytes: %v", err)
	}
	pub := priv.PubKey()
	msg := testMsg()
	const workers = 4
	done := make(chan struct{}, workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			sig := priv.Sign(msg)
			if !pub.VerifyBytes(msg, sig) {
				t.Error("signature rejected under concurrency")
			}
		}()
	}
	for i := 0; i < workers; i++ {
		<-done
	}
}
