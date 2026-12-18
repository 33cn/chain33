// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

// forsSecret derives FORS leaf secret 2p or 2p+1 of tree kappa.
func forsSecret(pp, seed []byte, idx uint32, kappa byte, leaf uint32) node {
	full := thFull(pp, addrForsPRF(idx, kappa, leaf/2), seed)
	return halfOf(int(leaf%2), full)
}

// forsLeafHash hashes a FORS leaf secret.
func forsLeafHash(pp []byte, idx uint32, kappa byte, leaf uint32, secret node) node {
	return th(pp, addrForsLeaf(idx, kappa, leaf), secret[:])
}

// forsNodeHash returns the FORS node hash of tree kappa.
func forsNodeHash(pp []byte, idx uint32, kappa byte) func(level int, j uint32, left, right node) node {
	return func(level int, j uint32, left, right node) node {
		return th(pp, addrForsNode(idx, kappa, byte(level%16), j), left[:], right[:])
	}
}

// forsLevels builds FORS tree kappa up to level 9: the scheme never hashes level 10.
func forsLevels(pp, seed []byte, idx uint32, kappa byte) [][]node {
	leaves := make([]node, 1<<ForsHeight)
	for l := range leaves {
		secret := forsSecret(pp, seed, idx, kappa, uint32(l))
		leaves[l] = forsLeafHash(pp, idx, kappa, uint32(l), secret)
	}
	return merkleLevels(forsNodeHash(pp, idx, kappa), leaves, ForsHeight-1)
}

// treeRecover returns the ordered level-9 node pair of FORS tree kappa that a
// claimed opening leads to. Climb levels 0..8, then order the node reached with
// the last path node by bit 9 of the leaf.
func treeRecover(pp []byte, idx uint32, kappa byte, leaf uint32, secret node, path []node) (node, node) {
	reached := forsLeafHash(pp, idx, kappa, leaf, secret)
	reached = merkleClimb(forsNodeHash(pp, idx, kappa), 0, leaf, reached, path[:ForsHeight-1])
	return merkleOrdered(leaf>>(ForsHeight-1), reached, path[ForsHeight-1])
}
