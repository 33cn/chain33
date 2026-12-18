// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"encoding/binary"
	"fmt"

	"github.com/33cn/chain33/common/crypto/sha3"
)

// The CIP-002 post-quantum sign type. leanSPHINCS-layered is crypto ID 262 and the
// pq-v2 address format is address ID 5; the canonical signature type is their
// EncodeSignID combination. The leanSPHINCS driver accepts only this address type
// through crypto.SignTyBinder, so a signature cannot derive a legacy
// address from the same public key.
const (
	// PQCryptoID is the leanSPHINCS crypto ID reserved by CIP-002.
	PQCryptoID int32 = 262
	// PQAddressID is the pq-v2 address ID reserved by CIP-002.
	PQAddressID int32 = 5
	// The config keys of the crypto and address drivers. They are repeated here so
	// the chain configuration can validate the pair without importing system drivers.
	pqCryptoDriverName  = "leansphincs"
	pqAddressDriverName = "pq"

	// pqTxDomain is the CIP-002 transaction domain separation tag.
	pqTxDomain = "C33-PQ-TX-v1"
)

// PQTxMsg returns the 32-byte message a CIP-002 PQ transaction signs:
// keccak256("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes).
// Binding Ty and chainID into the signed message is what stops a PQ signature
// from being replayed under another address type or on another chain.
func PQTxMsg(signID, chainID int32, unsignedTx []byte) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(PQTxPreimage(signID, chainID, unsignedTx))
	var out [32]byte
	h.Sum(out[:0])
	return out[:]
}

// PQTxPreimage returns the CIP-002 transaction signing preimage
// ("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes). The crypto
// driver hashes its input, so transaction signing and verification hand the driver
// this preimage rather than the 32-byte PQTxMsg digest.
func PQTxPreimage(signID, chainID int32, unsignedTx []byte) []byte {
	var prefix [8]byte
	binary.LittleEndian.PutUint32(prefix[:4], uint32(signID))
	binary.LittleEndian.PutUint32(prefix[4:], uint32(chainID))
	out := make([]byte, 0, len(pqTxDomain)+len(prefix)+len(unsignedTx))
	out = append(out, pqTxDomain...)
	out = append(out, prefix[:]...)
	out = append(out, unsignedTx...)
	return out
}

// CheckPQConfig returns an error when the leanSPHINCS crypto driver and the pq-v2
// address driver are not enabled together at the same height. The crypto and address
// enable heights are separate local settings; enabling only the signature driver
// would let verification accept a PQ sender whose address format is still disabled.
func (c *Chain33Config) CheckPQConfig() error {
	if c == nil || c.mcfg == nil {
		return nil
	}
	cryptoEnabled := false
	cryptoHeight := int64(0)
	if cfg := c.mcfg.Crypto; cfg != nil {
		for _, name := range cfg.EnableTypes {
			if name == pqCryptoDriverName {
				cryptoEnabled = true
				break
			}
		}
		if h, ok := cfg.EnableHeight[pqCryptoDriverName]; ok {
			cryptoHeight = h
		}
	}
	if cryptoHeight < 0 {
		cryptoEnabled = false
	}
	addressHeight := int64(-1)
	if cfg := c.mcfg.Address; cfg != nil {
		if h, ok := cfg.EnableHeight[pqAddressDriverName]; ok {
			addressHeight = h
		}
	}
	addressEnabled := addressHeight >= 0
	switch {
	case cryptoEnabled && !addressEnabled:
		return fmt.Errorf("crypto driver %q is enabled at height %d but address driver %q is disabled",
			pqCryptoDriverName, cryptoHeight, pqAddressDriverName)
	case !cryptoEnabled && addressEnabled:
		return fmt.Errorf("address driver %q is enabled at height %d but crypto driver %q is not enabled",
			pqAddressDriverName, addressHeight, pqCryptoDriverName)
	case cryptoEnabled && cryptoHeight != addressHeight:
		return fmt.Errorf("crypto driver %q is enabled at height %d, address driver %q at height %d; they must match",
			pqCryptoDriverName, cryptoHeight, pqAddressDriverName, addressHeight)
	}
	return nil
}
