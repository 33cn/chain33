// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"encoding/binary"
	"errors"
)

// ErrInvalidSignatureLen is returned when a signature is not SigSize bytes.
var ErrInvalidSignatureLen = errors.New("leansphincs: invalid signature length")

// layerSignature is one hypertree layer's signature: counter ‖ chains ‖ path.
type layerSignature struct {
	counter uint32
	values  [V]node
	path    []node
}

// treeOpening is one FORS opening: the secret and its height-10 path.
type treeOpening struct {
	secret node
	path   [ForsHeight]node
}

// signature is a decoded leanSPHINCS signature.
type signature struct {
	rho    node
	fors   [ForsTrees]treeOpening
	layers [Layers]layerSignature
}

// readNodes splits b into count nodes.
func readNodes(b []byte, count int) []node {
	out := make([]node, count)
	for i := range out {
		copy(out[i][:], b[i*N:])
	}
	return out
}

// decodeSignature decodes a signature; the length is the only check (Serialization.lean).
func decodeSignature(b []byte) (*signature, error) {
	if len(b) != SigSize {
		return nil, ErrInvalidSignatureLen
	}
	s := &signature{}
	copy(s.rho[:], b[:RandomizerLen])
	for k := 0; k < ForsTrees; k++ {
		off := forsOffset + TreeOpeningSize*k
		copy(s.fors[k].secret[:], b[off:off+N])
		path := readNodes(b[off+N:off+TreeOpeningSize], ForsHeight)
		copy(s.fors[k].path[:], path)
	}
	for i, offs := range [Layers][2]int{
		{bottomOffset, LowerHeight},
		{middleOffset, LowerHeight},
		{topOffset, TopHeight},
	} {
		off, height := offs[0], offs[1]
		s.layers[i].counter = binary.LittleEndian.Uint32(b[off : off+CounterLen])
		chains := readNodes(b[off+CounterLen:off+CounterLen+V*N], V)
		copy(s.layers[i].values[:], chains)
		pathOff := off + CounterLen + V*N
		s.layers[i].path = readNodes(b[pathOff:pathOff+height*N], height)
	}
	return s, nil
}

// encode serializes a signature.
func (s *signature) encode() []byte {
	out := make([]byte, 0, SigSize)
	out = append(out, s.rho[:]...)
	for k := range s.fors {
		out = append(out, s.fors[k].secret[:]...)
		for l := range s.fors[k].path {
			out = append(out, s.fors[k].path[l][:]...)
		}
	}
	for i := range s.layers {
		var c [CounterLen]byte
		binary.LittleEndian.PutUint32(c[:], s.layers[i].counter)
		out = append(out, c[:]...)
		for j := range s.layers[i].values {
			out = append(out, s.layers[i].values[j][:]...)
		}
		for _, p := range s.layers[i].path {
			out = append(out, p[:]...)
		}
	}
	return out
}
