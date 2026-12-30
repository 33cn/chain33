// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

// nodeHash returns the hypertree node hash of a layer and tree.
func nodeHash(pp []byte, layer byte, tree uint32) func(level int, j uint32, left, right node) node {
	return func(level int, j uint32, left, right node) node {
		return th(pp, addrNode(layer, tree, uint32(level%(TopHeight+1)), j), left[:], right[:])
	}
}

// merkleOrdered orders the children by the low bit of j: even means current is left.
func merkleOrdered(j uint32, current, sibling node) (node, node) {
	if j%2 == 0 {
		return current, sibling
	}
	return sibling, current
}

// merkleClimb hashes up one level per sibling, from leaf to root.
func merkleClimb(h func(level int, j uint32, left, right node) node,
	level int, j uint32, current node, siblings []node) node {
	for _, s := range siblings {
		left, right := merkleOrdered(j, current, s)
		current = h(level+1, j/2, left, right)
		level, j = level+1, j/2
	}
	return current
}

// merkleLevels builds every level of the tree over leaves: levels[l][j].
func merkleLevels(h func(level int, j uint32, left, right node) node,
	leaves []node, height int) [][]node {
	levels := make([][]node, height+1)
	levels[0] = leaves
	for level := 1; level <= height; level++ {
		below := levels[level-1]
		cur := make([]node, len(below)/2)
		for j := range cur {
			cur[j] = h(level, uint32(j), below[2*j], below[2*j+1])
		}
		levels[level] = cur
	}
	return levels
}

// merklePath returns the height siblings of leaf j, from the leaf up.
func merklePath(levels [][]node, height int, j uint32) []node {
	path := make([]node, height)
	for l := 0; l < height; l++ {
		path[l] = levels[l][(j>>uint(l))^1]
	}
	return path
}

// treeLevels builds every node of one hypertree layer's tree.
func treeLevels(pp, seed []byte, layer int, tree uint32) [][]node {
	height := layerHeight[layer]
	leaves := make([]node, 1<<uint(height))
	for j := range leaves {
		leaves[j] = otsPublicLeaf(pp, seed, otsKey{layer, tree, uint32(j)})
	}
	return merkleLevels(nodeHash(pp, byte(layer), tree), leaves, height)
}

// treeFold returns the root a path leads to from leaf e of tree.
func treeFold(pp []byte, layer int, tree uint32, e uint32, leaf node, path []node) node {
	return merkleClimb(nodeHash(pp, byte(layer), tree), 0, e, leaf, path)
}

// otsPublicLeaf is the public leaf of a one-time key: every chain walked to its end.
func otsPublicLeaf(pp, seed []byte, k otsKey) node {
	starts := chainStarts(pp, seed, k)
	var ends [V]node
	for i := 0; i < V; i++ {
		ends[i] = chain(pp, k, byte(i), 0, ChainLength-1, starts[i])
	}
	return otsLeafHash(pp, k, ends)
}
