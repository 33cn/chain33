// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

// chainStarts derives the 64 chain starts from the seed: chains 2j and 2j+1
// come from the two halves of thFull(P, A_prf(K, j), S).
func chainStarts(pp, seed []byte, k otsKey) [V]node {
	var starts [V]node
	for j := uint32(0); j < V/2; j++ {
		full := thFull(pp, addrPRF(k, j), seed)
		starts[2*j] = halfOf(0, full)
		starts[2*j+1] = halfOf(1, full)
	}
	return starts
}

// chainStep is one step of chain i from position mu.
func chainStep(pp []byte, k otsKey, i, mu byte, value node) node {
	return th(pp, addrChain(k, i, mu), value[:])
}

// chain walks chain i for steps positions from start.
func chain(pp []byte, k otsKey, i byte, start, steps byte, value node) node {
	for s := byte(0); s < steps; s++ {
		value = chainStep(pp, k, i, start+s, value)
	}
	return value
}

// otsLeafHash hashes the 64 chain ends into a one-time leaf.
func otsLeafHash(pp []byte, k otsKey, ends [V]node) node {
	buf := make([]byte, V*N)
	for i, e := range ends {
		copy(buf[i*N:], e[:])
	}
	return th(pp, addrLeaf(k), buf)
}

// otsLeaf reconstructs the leaf a claimed one-time signature leads to, or nil
// if the counter's encoding is not a codeword.
func otsLeaf(pp []byte, k otsKey, msg []byte, counter uint32, y [V]node) *node {
	x := encode(pp, k, msg, counter)
	if x == nil {
		return nil
	}
	var ends [V]node
	for i := 0; i < V; i++ {
		ends[i] = chain(pp, k, byte(i), x[i], ChainLength-1-x[i], y[i])
	}
	leaf := otsLeafHash(pp, k, ends)
	return &leaf
}
