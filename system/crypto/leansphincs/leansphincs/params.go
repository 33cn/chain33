// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package leansphincs implements leanSPHINCS-layered over Keccak-256, the
// Ethereum post-quantum hash-based signature of CIP-002.
//
// The parameter set follows EthLib (PR #152, head aa99d5f) as summarised in
// nconsigny/SPHINCS- docs/leanSphincs-layered-keccak.md: n = 16, a hypertree of
// three layers of heights 10 (top), 8 and 8, FORS 24 trees of height 10 without
// a root hash, WOTS+C with 64 chains of 4 positions and target sum 128, and a
// 32-byte message. Public keys are 32 bytes (root ‖ P), the secret key is a
// 32-byte seed and signatures are 7,740 bytes.
//
// The scheme is stateless: there is no one-time key counter to keep. A key is
// however only rated for 2^30 signatures; the caller has to enforce that.
package leansphincs

const (
	// N is the hash value and Merkle node size in bytes.
	N = 16
	// PublicParamLen is the size of the public parameter P.
	PublicParamLen = 16
	// AddressLen is the size of a tweakable-hash address.
	AddressLen = 16
	// MessageLen is the fixed message size leanSPHINCS signs.
	MessageLen = 32
	// RandomizerLen is the size of the per-signature randomizer R.
	RandomizerLen = 16
	// SeedLen is the size of the secret seed S_0.
	SeedLen = 32
	// CounterLen is the size of the WOTS+C counter.
	CounterLen = 4
	// HashLen is the full Keccak-256 output size.
	HashLen = 32

	// ChainLength is the number of positions of a WOTS+C chain (w = 4).
	ChainLength = 4
	// V is the number of WOTS+C chains.
	V = 64
	// TargetSum is the digit sum every WOTS+C layer has to match.
	TargetSum = 128

	// TopHeight is the height of the top hypertree layer.
	TopHeight = 10
	// LowerHeight is the height of the middle and bottom layers.
	LowerHeight = 8
	// Layers is the number of hypertree layers.
	Layers = 3
	// Height is the hypertree height h = 10 + 8 + 8.
	Height = TopHeight + 2*LowerHeight

	// ForsTrees is the number of FORS trees (k).
	ForsTrees = 24
	// ForsHeight is the FORS tree height (a).
	ForsHeight = 10

	// DigestCalls is the number of hashes the message digest needs.
	DigestCalls = (Height + ForsTrees*ForsHeight + 8*HashLen - 1) / (8 * HashLen)

	// PubKeySize is the encoded public key size: root ‖ P.
	PubKeySize = N + PublicParamLen
	// TreeOpeningSize is a FORS opening: one secret plus a height-10 path.
	TreeOpeningSize = N + ForsHeight*N
	// layerSigBaseLen is a layer signature without its tree path.
	layerSigBaseLen = CounterLen + V*N
	// layerSigLowerLen is the size of a middle or bottom layer signature.
	layerSigLowerLen = layerSigBaseLen + LowerHeight*N
	// layerSigTopLen is the size of the top layer signature.
	layerSigTopLen = layerSigBaseLen + TopHeight*N
	// SigSize is the encoded signature size, 7,740 bytes.
	SigSize = RandomizerLen + ForsTrees*TreeOpeningSize +
		2*layerSigLowerLen + layerSigTopLen
)

// signature offsets, from Serialization.lean
const (
	forsOffset   = RandomizerLen
	bottomOffset = forsOffset + ForsTrees*TreeOpeningSize
	middleOffset = bottomOffset + layerSigLowerLen
	topOffset    = middleOffset + layerSigLowerLen
)

// layerSigSize is the size of one layer signature: counter ‖ chains ‖ path.
func layerSigSize(height int) int {
	return layerSigBaseLen + height*N
}

// node is a truncated hash value: Th outputs the first N bytes.
type node [N]byte

// otsKey is the one-time key of a layer on the path of a hypertree index.
type otsKey struct {
	layer int
	tree  uint32
	leaf  uint32
}

var (
	layerHeight = [Layers]int{LowerHeight, LowerHeight, TopHeight}
	layerBelow  = [Layers]int{0, LowerHeight, 2 * LowerHeight}
)
