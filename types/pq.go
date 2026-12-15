// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"github.com/33cn/chain33/system/address/pq"
	lsp "github.com/33cn/chain33/system/crypto/leansphincs"
)

// The CIP-002 post-quantum sign type. leanSPHINCS-layered is crypto ID 262 and the
// pq-v2 address format is address ID 5; the canonical signature type is their
// EncodeSignID combination. No other address ID is allowed for crypto ID 262,
// because Signature.Ty is not covered by the signature itself and could otherwise
// be rewritten to derive a different sender address from the same public key.
const (
	// PQCryptoID is the leanSPHINCS crypto ID reserved by CIP-002.
	PQCryptoID = lsp.ID
	// PQAddressID is the pq-v2 address ID reserved by CIP-002.
	PQAddressID = pq.AddressID
)

// IsPQCryptoID reports whether signID selects the leanSPHINCS crypto driver.
func IsPQCryptoID(signID int32) bool {
	return ExtractCryptoID(signID) == PQCryptoID
}

// IsCanonicalPQSignID reports whether signID is exactly leanSPHINCS over pq-v2.
// Any other address ID with crypto ID 262 is not a valid PQ signature type.
func IsCanonicalPQSignID(signID int32) bool {
	return IsPQCryptoID(signID) && ExtractAddressID(signID) == PQAddressID
}

// PQTxMsg returns the 32-byte message a CIP-002 PQ transaction signs:
// keccak256("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes).
// Binding Ty and chainID into the signed message is what stops a PQ signature
// from being replayed under another address type or on another chain.
func PQTxMsg(signID, chainID int32, unsignedTx []byte) []byte {
	return lsp.PQTxMsg(signID, chainID, unsignedTx)
}

// PQTxPreimage returns the CIP-002 transaction signing preimage
// ("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes). The crypto
// driver hashes its input, so transaction signing and verification hand the driver
// this preimage rather than the 32-byte PQTxMsg digest.
func PQTxPreimage(signID, chainID int32, unsignedTx []byte) []byte {
	return lsp.PQTxPreimage(signID, chainID, unsignedTx)
}
