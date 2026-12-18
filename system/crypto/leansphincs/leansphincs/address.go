// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

// Address type codes (Address.lean: AddressType.code).
const (
	tPRF      = 0
	tChain    = 1
	tLeaf     = 2
	tNode     = 3
	tEncoding = 4
	tParam    = 5
	tRnd      = 7
	tMsg      = 12
	tForsPRF  = 14
	tForsLeaf = 15
	tForsNode = 17
)

// addr is a 16-byte address: [ lo:4 | hi:3 | type+32·step:1 | layer:1 | tree:4 | zero:3 ].
type addr [AddressLen]byte

// encodeAddress builds an address from its fields (encodeAddress).
func encodeAddress(typ, step byte, layer byte, tree, hi, lo uint32) addr {
	var a addr
	a[0], a[1], a[2], a[3] = byte(lo), byte(lo>>8), byte(lo>>16), byte(lo>>24)
	a[4], a[5], a[6] = byte(hi), byte(hi>>8), byte(hi>>16)
	a[7], a[8] = typ+32*step, layer
	a[9], a[10], a[11], a[12] = byte(tree), byte(tree>>8), byte(tree>>16), byte(tree>>24)
	// a[13], a[14], a[15] stay zero
	return a
}

// keyAddress builds an address with the layer and tree of key k and k.leaf in lo.
func keyAddress(typ, step byte, k otsKey, hi uint32) addr {
	return encodeAddress(typ, step, byte(k.layer), k.tree, hi, k.leaf)
}

// otsKeyOfIndex returns the one-time key of layer on the path of idx.
func otsKeyOfIndex(layer int, idx uint32) otsKey {
	below, height := layerBelow[layer], layerHeight[layer]
	return otsKey{layer, idx >> (below + height), (idx >> below) & ((1 << height) - 1)}
}

// addrPRF returns A_prf(K, j) for chains 2j and 2j+1.
func addrPRF(k otsKey, j uint32) addr {
	return keyAddress(tPRF, 0, k, j)
}

// addrChain returns A_chain(K, i, mu) for chain i stepping from position mu.
func addrChain(k otsKey, i, mu byte) addr {
	return keyAddress(tChain, mu, k, uint32(i))
}

// addrLeaf returns A_leaf(K).
func addrLeaf(k otsKey) addr {
	return keyAddress(tLeaf, 0, k, 0)
}

// addrEncoding returns A_enc(K).
func addrEncoding(k otsKey) addr {
	return keyAddress(tEncoding, 0, k, 0)
}

// addrNode returns A_node(layer, tree, level, j).
func addrNode(layer byte, tree uint32, level, j uint32) addr {
	return encodeAddress(tNode, 0, layer, tree, level, j)
}

// addrMsg returns A_msg(c) for message digest call c.
func addrMsg(c byte) addr {
	return encodeAddress(tMsg, 0, 0, 0, uint32(c), 0)
}

// forsHi returns kappa + 64·position for FORS address hi fields.
func forsHi(kappa byte, position uint32) uint32 {
	return uint32(kappa) + 64*position
}

// forsNodePosition returns level + 16·j for FORS node positions.
func forsNodePosition(level byte, j uint32) uint32 {
	return uint32(level) + 16*j
}

// addrForsPRF returns A_fors_prf(idx, kappa, p) for FORS secrets 2p and 2p+1.
func addrForsPRF(idx uint32, kappa byte, p uint32) addr {
	return encodeAddress(tForsPRF, 0, 0, 0, forsHi(kappa, p), idx)
}

// addrForsLeaf returns A_fors_leaf(idx, kappa, leaf).
func addrForsLeaf(idx uint32, kappa byte, leaf uint32) addr {
	return encodeAddress(tForsLeaf, 0, 0, 0, forsHi(kappa, leaf), idx)
}

// addrForsNode returns A_fors_node(idx, kappa, level, j).
func addrForsNode(idx uint32, kappa byte, level byte, j uint32) addr {
	return encodeAddress(tForsNode, 0, 0, 0, forsHi(kappa, forsNodePosition(level, j)), idx)
}

// Two global addresses (signer-only).
var (
	addrParamGlobal = encodeAddress(tParam, 0, 0, 0, 0, 0)
	addrRndGlobal   = encodeAddress(tRnd, 0, 0, 0, 0, 0)
)
