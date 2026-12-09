// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pq

import (
	"bytes"
	"strings"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/decred/base58"
)

// testPubKey is the fixed public key the pinned vector was computed from.
func testPubKey() []byte {
	pk := make([]byte, 32)
	for i := range pk {
		pk[i] = byte(11*i + 5)
	}
	return pk
}

// TestPubKeyToAddrVector pins the address of a fixed key. The expected hash,
// checksum and string were computed with an independent Keccak-256 and base58
// implementation, so a change in the encoding shows up here.
func TestPubKeyToAddrVector(t *testing.T) {
	const wantAddr = "2LGY93gb3iewjA9LrBtDKwBoUK3UyVCB7VCc4P9jDWwA2Vi8cN8Q"
	const wantHash = "78e84ba91f2b975dc36a49faa2c8139a3c74e2512de39be787bc820a5fb2eb00"
	d := &pqDriver{}
	if got := d.PubKeyToAddr(testPubKey()); got != wantAddr {
		t.Fatalf("address=%q, want %q", got, wantAddr)
	}
	raw, err := d.FromString(wantAddr)
	if err != nil {
		t.Fatalf("decode pinned address: %v", err)
	}
	if got := strings.ToLower(hexString(raw)); got != wantHash {
		t.Fatalf("hash=%s, want %s", got, wantHash)
	}
	if d.ToString(raw) != wantAddr {
		t.Fatalf("ToString does not round trip to %q", wantAddr)
	}
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&0xf])
	}
	return string(out)
}

// TestAddressLayout checks the decoded length, version and algorithm byte.
func TestAddressLayout(t *testing.T) {
	d := &pqDriver{}
	raw := base58.Decode(d.PubKeyToAddr(testPubKey()))
	if raw == nil {
		t.Fatal("address does not decode as base58")
	}
	if len(raw) != AddrLen || AddrLen != 38 {
		t.Fatalf("decoded length %d, want %d/38", len(raw), AddrLen)
	}
	if raw[0] != Version || Version != 9 {
		t.Fatalf("version %d, want %d/9", raw[0], Version)
	}
	if raw[1] != AlgoLeanSPHINCS || AlgoLeanSPHINCS != 1 {
		t.Fatalf("algoID %d, want %d/1", raw[1], AlgoLeanSPHINCS)
	}
	// The address must be usable inside a sign ID: address ID 5 fits the 3-bit field.
	if !address.IsValidAddressID(AddressID) {
		t.Fatalf("address ID %d is out of range", AddressID)
	}
}

// TestValidateAddr checks that every single-byte corruption is rejected.
func TestValidateAddr(t *testing.T) {
	d := &pqDriver{}
	addrStr := d.PubKeyToAddr(testPubKey())
	if err := d.ValidateAddr(addrStr); err != nil {
		t.Fatalf("valid address rejected: %v", err)
	}
	raw := base58.Decode(addrStr)
	for i := range raw {
		bad := make([]byte, len(raw))
		copy(bad, raw)
		bad[i] ^= 0x01
		if err := d.ValidateAddr(base58.Encode(bad)); err == nil {
			t.Fatalf("corrupted byte %d accepted", i)
		}
	}
	// Truncated and extended payloads, and non-base58 input.
	if err := d.ValidateAddr(base58.Encode(raw[:len(raw)-1])); err == nil {
		t.Fatal("truncated address accepted")
	}
	if err := d.ValidateAddr(base58.Encode(append(raw, 0x00))); err == nil {
		t.Fatal("extended address accepted")
	}
	if err := d.ValidateAddr("0OIl"); err == nil {
		t.Fatal("non-base58 address accepted")
	}
	if err := d.ValidateAddr(""); err == nil {
		t.Fatal("empty address accepted")
	}
}

// TestWrongAlgoID checks the algorithm ID is part of the address contract.
func TestWrongAlgoID(t *testing.T) {
	d := &pqDriver{}
	raw := base58.Decode(d.PubKeyToAddr(testPubKey()))
	bad := make([]byte, len(raw))
	copy(bad, raw)
	bad[1] = 2 // algoID 2 is not defined by CIP-002
	if err := d.ValidateAddr(base58.Encode(bad)); err == nil {
		t.Fatal("unknown algorithm ID accepted")
	}
	// Even with a recomputed checksum the unknown algorithm must be refused.
	fixed := encodeAddr(raw[2 : 2+HashLen])
	fixed[1] = 2
	if err := d.ValidateAddr(base58.Encode(fixed)); err == nil {
		t.Fatal("unknown algorithm ID accepted with a valid checksum")
	}
}

// TestToStringRejectsBadPayload checks ToString needs exactly the 32-byte hash.
func TestToStringRejectsBadPayload(t *testing.T) {
	d := &pqDriver{}
	for _, n := range []int{0, 20, 31, 33, 38} {
		if got := d.ToString(make([]byte, n)); got != "" {
			t.Fatalf("ToString of %d bytes returned %q", n, got)
		}
	}
}

// TestDriverNameAndCryptoID checks the driver identity a wallet relies on.
func TestDriverNameAndCryptoID(t *testing.T) {
	d := &pqDriver{}
	if d.GetName() != Name || Name != "pq" {
		t.Fatalf("driver name %q", d.GetName())
	}
	if d.CryptoID() != CryptoID || CryptoID != 262 {
		t.Fatalf("crypto ID %d, want 262", d.CryptoID())
	}
	// The optional interface must be visible through the address package.
	if got := address.GetCryptoID(AddressID); got != CryptoID {
		t.Fatalf("address.GetCryptoID(%d)=%d, want %d", AddressID, got, CryptoID)
	}
	if got := address.GetCryptoID(0); got != 0 {
		t.Fatalf("btc driver must not declare a crypto ID, got %d", got)
	}
	if got := address.GetCryptoID(99); got != 0 {
		t.Fatalf("unknown address ID must return 0, got %d", got)
	}
}

// TestFormatAddr checks pq-v2 has a single string form.
func TestFormatAddr(t *testing.T) {
	d := &pqDriver{}
	addrStr := d.PubKeyToAddr(testPubKey())
	if got := d.FormatAddr(addrStr); got != addrStr {
		t.Fatalf("FormatAddr=%q", got)
	}
}

// TestDistinctKeysDistinctAddresses checks the hash is not degenerate.
func TestDistinctKeysDistinctAddresses(t *testing.T) {
	d := &pqDriver{}
	seen := make(map[string]struct{}, 4)
	for i := 0; i < 4; i++ {
		pk := testPubKey()
		pk[0] = byte(i)
		a := d.PubKeyToAddr(pk)
		if _, ok := seen[a]; ok {
			t.Fatalf("address collision at key %d", i)
		}
		seen[a] = struct{}{}
	}
	// The hash must depend on the whole public key, not just a prefix.
	a := d.PubKeyToAddr(testPubKey())
	pk := testPubKey()
	pk[31] ^= 1
	if a == d.PubKeyToAddr(pk) {
		t.Fatal("address ignores the last public key byte")
	}
	// And it must not be the identity of the key bytes.
	if bytes.Equal(base58.Decode(a)[2:34], testPubKey()) {
		t.Fatal("address is not hashed")
	}
}
