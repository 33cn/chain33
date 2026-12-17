// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// TestLayoutConstants pins the sizes CIP-002 and EthLib fix.
func TestLayoutConstants(t *testing.T) {
	if SigSize != 7740 {
		t.Fatalf("SigSize=%d, want 7740", SigSize)
	}
	if layerSigSize(LowerHeight) != 1156 || layerSigSize(TopHeight) != 1188 {
		t.Fatalf("layer signature sizes %d/%d, want 1156/1188",
			layerSigSize(LowerHeight), layerSigSize(TopHeight))
	}
	if bottomOffset != 4240 || middleOffset != 5396 || topOffset != 6552 {
		t.Fatalf("offsets %d/%d/%d, want 4240/5396/6552", bottomOffset, middleOffset, topOffset)
	}
	if topOffset+layerSigSize(TopHeight) != SigSize {
		t.Fatal("top layer does not end at SigSize")
	}
	if PubKeySize != 32 || TreeOpeningSize != 176 || Height != 26 {
		t.Fatalf("pubkey=%d opening=%d height=%d", PubKeySize, TreeOpeningSize, Height)
	}
	if DigestCalls != 2 {
		t.Fatalf("DigestCalls=%d, want 2", DigestCalls)
	}
}

// TestAddressEncoding pins the 16-byte address layout: every field little endian.
func TestAddressEncoding(t *testing.T) {
	a := encodeAddress(1, 2, 3, 0x11223344, 0x556677, 0x8899aabb)
	want, err := hex.DecodeString("bbaa9988" + "776655" + "41" + "03" + "44332211" + "000000")
	if err != nil {
		t.Fatal(err)
	}
	// type + 32*step = 1 + 64 = 65 = 0x41
	if !bytes.Equal(a[:], want) {
		t.Fatalf("address=%x, want %x", a[:], want)
	}
}

// TestAddressFields checks the layer and tree bytes a hypertree address carries.
func TestAddressFields(t *testing.T) {
	k := otsKeyOfIndex(0, 5)
	if k.layer != 0 || k.tree != 5>>8 || k.leaf != 5&0xff {
		t.Fatalf("bottom key %+v", k)
	}
	k = otsKeyOfIndex(1, 5)
	if k.layer != 1 || k.tree != 5>>16 || k.leaf != (5>>8)&0xff {
		t.Fatalf("middle key %+v", k)
	}
	k = otsKeyOfIndex(2, 5)
	if k.layer != 2 || k.tree != 0 || k.leaf != 5>>16 {
		t.Fatalf("top key %+v", k)
	}
	// the largest index: bottom tree < 2^18, top leaf < 2^10
	k = otsKeyOfIndex(0, 1<<Height-1)
	if k.tree >= 1<<18 {
		t.Fatalf("bottom tree %d out of range", k.tree)
	}
	k = otsKeyOfIndex(2, 1<<Height-1)
	if k.leaf >= 1<<TopHeight {
		t.Fatalf("top leaf %d out of range", k.leaf)
	}
}

// TestDigitsTargetSum checks the two-bit digit encoding and the target sum gate.
func TestDigitsTargetSum(t *testing.T) {
	var zero node
	if codeword(zero) != nil {
		t.Fatal("all-zero digit sum must be rejected")
	}
	var ff node
	for i := range ff {
		ff[i] = 0xff
	}
	if codeword(ff) != nil {
		t.Fatal("all-three digit sum (192) must be rejected")
	}
	// 0xaa repeated: every two-bit digit is 2, so the sum is 64*2 = 128.
	var aa node
	for i := range aa {
		aa[i] = 0xaa
	}
	x := codeword(aa)
	if x == nil {
		t.Fatal("digit sum 128 must be a codeword")
	}
	for i := range x {
		if x[i] != 2 {
			t.Fatalf("digit %d = %d, want 2", i, x[i])
		}
	}
	// 63 twos and one three sums to 129, 63 twos and one one to 127: both rejected.
	over := aa
	over[0] = 0xab // digit 0 = 3
	if codeword(over) != nil {
		t.Fatal("digit sum 129 must be rejected")
	}
	under := aa
	under[0] = 0xa9 // digit 0 = 1
	if codeword(under) != nil {
		t.Fatal("digit sum 127 must be rejected")
	}
}

// TestDigestBitLayout checks that idx is bits 0..25 and the FORS leaves follow at 10-bit strides.
func TestDigestBitLayout(t *testing.T) {
	var d [2 * HashLen]byte
	d[0] = 0x03 // idx bits 0,1
	if idx := digestIndex(d[:]); idx != 3 {
		t.Fatalf("idx=%d, want 3", idx)
	}
	// bit 25 is the highest bit of idx; bit 26 is the first FORS leaf bit.
	d[3] = 0x02 // bit 25
	if idx := digestIndex(d[:]); idx != 3+(1<<25) {
		t.Fatalf("idx=%d, want %d", idx, 3+(1<<25))
	}
	// bit 26 is the first FORS leaf bit: it must not move idx.
	d[3] |= 0x04
	if idx := digestIndex(d[:]); idx != 3+(1<<25) {
		t.Fatalf("idx=%d after setting bit 26, want %d", idx, 3+(1<<25))
	}
	leaves := digestLeaves(d[:])
	if leaves[0] != 1 {
		t.Fatalf("FORS leaf 0 = %d, want 1", leaves[0])
	}
	for k := 1; k < ForsTrees; k++ {
		if leaves[k] != 0 {
			t.Fatalf("FORS leaf %d = %d, want 0", k, leaves[k])
		}
	}
	// leaf 23 lives entirely in D_1: bits 256..265.
	var e [2 * HashLen]byte
	e[32] = 0x01
	if l := digestLeaves(e[:])[23]; l != 1 {
		t.Fatalf("FORS leaf 23 = %d, want 1", l)
	}
}

// TestSignVerifyRoundtrip signs and verifies, then checks the signature rejects tampering.
func TestSignVerifyRoundtrip(t *testing.T) {
	seed := make([]byte, SeedLen)
	for i := range seed {
		seed[i] = byte(7*i + 3)
	}
	s, err := NewSigner(seed)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	pk := s.PublicKey()
	if len(pk) != PubKeySize {
		t.Fatalf("pk len=%d", len(pk))
	}
	msg := make([]byte, MessageLen)
	for i := range msg {
		msg[i] = byte(11 * i)
	}
	sig, err := s.Sign(msg)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if len(sig) != SigSize {
		t.Fatalf("sig len=%d, want %d", len(sig), SigSize)
	}
	if !Verify(pk, msg, sig) {
		t.Fatal("valid signature rejected")
	}
	// Deterministic: the same key and message give the same signature.
	sig2, err := s.Sign(msg)
	if err != nil {
		t.Fatalf("re-sign: %v", err)
	}
	if !bytes.Equal(sig, sig2) {
		t.Fatal("signature is not deterministic")
	}
	// Wrong message and wrong key must fail.
	other := make([]byte, MessageLen)
	copy(other, msg)
	other[0] ^= 1
	if Verify(pk, other, sig) {
		t.Fatal("signature accepted for a different message")
	}
	otherPK := make([]byte, PubKeySize)
	copy(otherPK, pk)
	otherPK[0] ^= 1
	if Verify(otherPK, msg, sig) {
		t.Fatal("signature accepted under a different root")
	}
	otherPK = make([]byte, PubKeySize)
	copy(otherPK, pk)
	otherPK[N] ^= 1
	if Verify(otherPK, msg, sig) {
		t.Fatal("signature accepted under a different P")
	}
	// Every single-byte flip must be rejected.
	for i := range sig {
		tampered := make([]byte, len(sig))
		copy(tampered, sig)
		tampered[i] ^= 0x01
		if Verify(pk, msg, tampered) {
			t.Fatalf("tampered signature accepted at byte %d", i)
		}
	}
	// Malformed inputs are rejected rather than panicking.
	if Verify(pk, msg, sig[:len(sig)-1]) {
		t.Fatal("short signature accepted")
	}
	if Verify(pk, msg[:MessageLen-1], sig) {
		t.Fatal("short message accepted")
	}
	if Verify(pk[:PubKeySize-1], msg, sig) {
		t.Fatal("short public key accepted")
	}
	if Verify(append(append([]byte(nil), pk...), 0), msg, sig) {
		t.Fatal("overlong public key accepted")
	}
	if Verify(pk, append(append([]byte(nil), msg...), 0), sig) {
		t.Fatal("overlong message accepted")
	}
	if Verify(pk, msg, append(append([]byte(nil), sig...), 0)) {
		t.Fatal("overlong signature accepted")
	}
}

// TestSignRejectsBadInput checks the input length gates on the signer.
func TestSignRejectsBadInput(t *testing.T) {
	if _, err := NewSigner(make([]byte, SeedLen-1)); err != ErrInvalidSeedLen {
		t.Fatalf("short seed: %v", err)
	}
	if _, err := KeyGen(make([]byte, SeedLen+1)); err != ErrInvalidSeedLen {
		t.Fatalf("long seed: %v", err)
	}
	s, err := NewSigner(make([]byte, SeedLen))
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	if _, err := s.Sign(make([]byte, MessageLen+1)); err != ErrInvalidMessageLen {
		t.Fatalf("long message: %v", err)
	}
	for _, n := range []int{0, 1, MessageLen - 1} {
		if _, err := s.Sign(make([]byte, n)); err != ErrInvalidMessageLen {
			t.Fatalf("short message length %d: %v", n, err)
		}
	}
}

// TestDecodeSignatureLength checks the only length rule of decodeSignature.
func TestDecodeSignatureLength(t *testing.T) {
	for _, n := range []int{0, 1, SigSize - 1, SigSize + 1} {
		if _, err := decodeSignature(make([]byte, n)); err == nil {
			t.Fatalf("decode of %d bytes accepted", n)
		}
	}
}

// BenchmarkSign measures a full signature; the first iteration includes keygen.
func BenchmarkSign(b *testing.B) {
	seed := make([]byte, SeedLen)
	for i := range seed {
		seed[i] = byte(3*i + 1)
	}
	s, err := NewSigner(seed)
	if err != nil {
		b.Fatalf("new signer: %v", err)
	}
	msg := make([]byte, MessageLen)
	for i := range msg {
		msg[i] = byte(5 * i)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.Sign(msg); err != nil {
			b.Fatalf("sign: %v", err)
		}
	}
}

// BenchmarkVerify measures verification, which is the cost a node pays per PQ transaction.
func BenchmarkVerify(b *testing.B) {
	seed := make([]byte, SeedLen)
	for i := range seed {
		seed[i] = byte(3*i + 2)
	}
	s, err := NewSigner(seed)
	if err != nil {
		b.Fatalf("new signer: %v", err)
	}
	msg := make([]byte, MessageLen)
	sig, err := s.Sign(msg)
	if err != nil {
		b.Fatalf("sign: %v", err)
	}
	pk := s.PublicKey()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !Verify(pk, msg, sig) {
			b.Fatal("verify failed")
		}
	}
}
