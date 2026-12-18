// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pq implements the pq-v2 address driver of CIP-002 (address ID 5).
//
// The encoding is version(1)=9 ‖ algoID(1)=1 ‖ hash(32) ‖ checksum(4), 38 bytes
// before base58: hash = keccak256("C33-PQ-ADDR-v1" ‖ algoID ‖ pubkey) and
// checksum = keccak256(keccak256(version ‖ algoID ‖ hash))[:4]. The 32-byte hash
// is what lifts post-quantum preimage security to about 128 bits; the old 20-byte
// address formats keep their meaning and exit through the sunset schedule.
package pq

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/33cn/chain33/common/address"
	spx "github.com/33cn/chain33/system/crypto/leansphincs/leansphincs"
	"github.com/decred/base58"
)

const (
	// AddressID is the address ID reserved for pq-v2 in CIP-002.
	AddressID = 5
	// Name is the address driver name.
	Name = "pq"
	// Version is the pq-v2 address version byte.
	Version = 9
	// AlgoLeanSPHINCS is the only algorithm ID CIP-002 allows in an address.
	AlgoLeanSPHINCS = 1
	// HashLen is the address hash size.
	HashLen = 32
	// AddrLen is the decoded address size: version ‖ algoID ‖ hash ‖ checksum.
	AddrLen = 1 + 1 + HashLen + 4
	// CryptoID is the crypto ID a pq-v2 address signs with.
	CryptoID = 262
)

// ErrInvalidAddr is returned for an address that is not a valid pq-v2 address.
var ErrInvalidAddr = errors.New("pq: invalid address")

// pq is the pq-v2 address driver.
type pqDriver struct{}

func init() {
	// The pq-v2 format is disabled by default; enable it at a block height through
	// [address.enableHeight] pq=<height> together with the leanSPHINCS crypto driver.
	address.RegisterDriver(AddressID, &pqDriver{}, -1)
}

// hashPubKey returns keccak256("C33-PQ-ADDR-v1" ‖ algoID ‖ pubkey).
func hashPubKey(pubKey []byte) []byte {
	sum := spx.Keccak256([]byte("C33-PQ-ADDR-v1"), []byte{AlgoLeanSPHINCS}, pubKey)
	return sum[:]
}

// encodeAddr assembles version ‖ algoID ‖ hash ‖ checksum.
func encodeAddr(hash []byte) []byte {
	raw := make([]byte, AddrLen)
	raw[0] = Version
	raw[1] = AlgoLeanSPHINCS
	copy(raw[2:2+HashLen], hash)
	inner := spx.Keccak256(raw[:2+HashLen])
	outer := spx.Keccak256(inner[:])
	copy(raw[2+HashLen:], outer[:4])
	return raw
}

// PubKeyToAddr converts a 32-byte leanSPHINCS public key to a pq-v2 address.
func (p *pqDriver) PubKeyToAddr(pubKey []byte) string {
	return base58.Encode(encodeAddr(hashPubKey(pubKey)))
}

// ValidateAddr reports whether addr is a valid pq-v2 address.
func (p *pqDriver) ValidateAddr(addr string) error {
	_, err := decode(addr)
	return err
}

// GetName returns the driver name.
func (p *pqDriver) GetName() string {
	return Name
}

// ToString encodes a 32-byte address hash to a pq-v2 address string.
func (p *pqDriver) ToString(addr []byte) string {
	if len(addr) != HashLen {
		return ""
	}
	return base58.Encode(encodeAddr(addr))
}

// FromString decodes a pq-v2 address to its 32-byte hash.
func (p *pqDriver) FromString(addr string) ([]byte, error) {
	return decode(addr)
}

// FormatAddr returns addr unchanged; pq-v2 has one string form.
func (p *pqDriver) FormatAddr(addr string) string { return addr }

// CryptoID reports the crypto driver a pq-v2 address signs with, so a wallet can
// pick the signature algorithm from the address ID alone.
func (p *pqDriver) CryptoID() int32 { return CryptoID }

// decode validates a pq-v2 address and returns its hash.
func decode(addr string) ([]byte, error) {
	raw := base58.Decode(addr)
	if raw == nil {
		return nil, address.ErrDecodeBase58
	}
	if len(raw) != AddrLen {
		return nil, address.ErrAddressLength
	}
	if raw[0] != Version {
		return nil, fmt.Errorf("%w: version %d", address.ErrCheckVersion, raw[0])
	}
	if raw[1] != AlgoLeanSPHINCS {
		return nil, fmt.Errorf("%w: algoID %d", ErrInvalidAddr, raw[1])
	}
	inner := spx.Keccak256(raw[:2+HashLen])
	outer := spx.Keccak256(inner[:])
	if !bytes.Equal(outer[:4], raw[2+HashLen:]) {
		return nil, address.ErrCheckChecksum
	}
	hash := make([]byte, HashLen)
	copy(hash, raw[2:2+HashLen])
	return hash, nil
}
