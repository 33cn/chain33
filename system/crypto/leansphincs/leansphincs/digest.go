// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"encoding/binary"
)

// randomizer returns R = Th(P, A_rnd, S ‖ m).
func randomizer(pp, seed, m []byte) node {
	return th(pp, addrRndGlobal, seed, m)
}

// messageDigest returns D = D_0 ‖ D_1, D_c = H(P, A_msg(c), m ‖ R).
func messageDigest(pp, m []byte, rho node) [2 * HashLen]byte {
	var d [2 * HashLen]byte
	for c := 0; c < DigestCalls; c++ {
		full := thFull(pp, addrMsg(byte(c)), m, rho[:])
		copy(d[c*HashLen:], full[:])
	}
	return d
}

// digestIndex returns the hypertree index: bits 0..25 of the digest.
func digestIndex(d []byte) uint32 {
	return uint32(binary.LittleEndian.Uint64(d[:8])) & (1<<Height - 1)
}

// digestLeaves returns the 24 FORS leaf indices: bits 26+10k .. 35+10k.
func digestLeaves(d []byte) [ForsTrees]uint32 {
	var leaves [ForsTrees]uint32
	for k := 0; k < ForsTrees; k++ {
		var v uint32
		for b := 0; b < ForsHeight; b++ {
			pos := Height + ForsHeight*k + b
			v |= uint32((d[pos/8]>>uint(pos%8))&1) << uint(b)
		}
		leaves[k] = v
	}
	return leaves
}
