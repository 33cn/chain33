// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"github.com/33cn/chain33/common/crypto/sha3"
)

// Keccak256 returns the Ethereum Keccak-256 digest (original Keccak padding, the
// EVM opcode), which is the only primitive leanSPHINCS relies on.
func Keccak256(data ...[]byte) [HashLen]byte {
	h := sha3.NewLegacyKeccak256()
	for _, d := range data {
		h.Write(d)
	}
	var out [HashLen]byte
	h.Sum(out[:0])
	return out
}

// thFull is H(P ‖ A ‖ M), all 32 bytes. The signer splits it into two secrets.
func thFull(pp []byte, a addr, parts ...[]byte) [HashLen]byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(pp)
	h.Write(a[:])
	for _, p := range parts {
		h.Write(p)
	}
	var out [HashLen]byte
	h.Sum(out[:0])
	return out
}

// th is Th(P, A, M) = H(P ‖ A ‖ M)[0:16].
func th(pp []byte, a addr, parts ...[]byte) node {
	full := thFull(pp, a, parts...)
	var n node
	copy(n[:], full[:N])
	return n
}

// halfOf returns H_0 (bytes 0..15) or H_1 (bytes 16..31) of a full hash.
func halfOf(half int, full [HashLen]byte) node {
	var n node
	copy(n[:], full[half*N:half*N+N])
	return n
}
