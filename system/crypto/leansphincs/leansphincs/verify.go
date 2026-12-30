// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

// layerRoot returns the root a layer signature leads to, or nil if its counter's
// encoding is not a codeword.
func layerRoot(pp []byte, layer int, idx uint32, msg []byte, s *layerSignature) *node {
	k := otsKeyOfIndex(layer, idx)
	leaf := otsLeaf(pp, k, msg, s.counter, s.values)
	if leaf == nil {
		return nil
	}
	root := treeFold(pp, layer, k.tree, k.leaf, *leaf, s.path)
	return &root
}

// Verify reports whether sig is a valid leanSPHINCS signature of msg under pk.
// pk is root ‖ P and msg must be MessageLen bytes; sig must be SigSize bytes.
func Verify(pk, msg, sig []byte) bool {
	if len(pk) != PubKeySize || len(msg) != MessageLen {
		return false
	}
	s, err := decodeSignature(sig)
	if err != nil {
		return false
	}
	var root, pp node
	copy(root[:], pk[:N])
	copy(pp[:], pk[N:])

	d := messageDigest(pp[:], msg, s.rho)
	idx := digestIndex(d[:])
	leaves := digestLeaves(d[:])

	forsKey := make([]byte, 0, ForsTrees*2*N)
	for k := 0; k < ForsTrees; k++ {
		kappa := byte(k)
		left, right := treeRecover(pp[:], idx, kappa, leaves[k], s.fors[k].secret, s.fors[k].path[:])
		forsKey = append(forsKey, left[:]...)
		forsKey = append(forsKey, right[:]...)
	}

	msgLayer := forsKey
	for layer := 0; layer < Layers; layer++ {
		r := layerRoot(pp[:], layer, idx, msgLayer, &s.layers[layer])
		if r == nil {
			return false
		}
		msgLayer = r[:]
	}
	return equalNode(msgLayer, root)
}

// equalNode reports whether a 16-byte slice equals a node.
func equalNode(b []byte, n node) bool {
	if len(b) != N {
		return false
	}
	for i := 0; i < N; i++ {
		if b[i] != n[i] {
			return false
		}
	}
	return true
}
