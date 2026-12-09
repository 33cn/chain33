// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"encoding/binary"
)

// digits returns the 64 two-bit digits of d as a little-endian 128-bit number.
func digits(d node) [V]byte {
	val := binary.LittleEndian.Uint64(d[:8])
	val2 := binary.LittleEndian.Uint64(d[8:])
	var x [V]byte
	for i := 0; i < 32; i++ {
		x[i] = byte((val >> (2 * i)) & 3)
	}
	for i := 32; i < 64; i++ {
		x[i] = byte((val2 >> (2 * (i - 32))) & 3)
	}
	return x
}

// codeword returns the digits when their sum is TargetSum, else nil.
func codeword(d node) []byte {
	x := digits(d)
	sum := 0
	for _, v := range x {
		sum += int(v)
	}
	if sum != TargetSum {
		return nil
	}
	out := make([]byte, V)
	for i := range x {
		out[i] = x[i]
	}
	return out
}

// encode returns codeword? (Th(P, A_enc(K), msg ‖ LE32(c))).
func encode(pp []byte, k otsKey, msg []byte, counter uint32) []byte {
	var cBuf [CounterLen]byte
	binary.LittleEndian.PutUint32(cBuf[:], counter)
	return codeword(th(pp, addrEncoding(k), msg, cBuf[:]))
}
