// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	// ErrInvalidSeedLen is returned when a seed is not SeedLen bytes.
	ErrInvalidSeedLen = errors.New("leansphincs: invalid seed length")
	// ErrInvalidMessageLen is returned when a message is not MessageLen bytes.
	ErrInvalidMessageLen = errors.New("leansphincs: invalid message length")
	// ErrNoCounter is returned when no counter yields a codeword.
	ErrNoCounter = errors.New("leansphincs: no codeword within the counter limit")
)

// seedTag prefixes the seed before hashing (schemeSeed).
var seedTag = []byte("leanSPHINCS")

// schemeSeed returns S = H("leanSPHINCS" ‖ S_0).
func schemeSeed(seed0 []byte) ([]byte, error) {
	if len(seed0) != SeedLen {
		return nil, ErrInvalidSeedLen
	}
	sum := Keccak256(seedTag, seed0)
	return sum[:], nil
}

// publicParamOf returns P = Th(0^128, A_param, S).
func publicParamOf(seed []byte) node {
	return th(make([]byte, PublicParamLen), addrParamGlobal, seed)
}

// Signer holds a key's expanded state. Building it computes the top tree, which
// is reused by every signature; keep one Signer per key rather than rebuilding it.
type Signer struct {
	seed []byte
	pp   node
	top  [][]node
	root node
}

// NewSigner derives a Signer from a 32-byte seed S_0.
func NewSigner(seed0 []byte) (*Signer, error) {
	seed, err := schemeSeed(seed0)
	if err != nil {
		return nil, err
	}
	return newSignerFromSeed(seed), nil
}

// newSignerFromSeed derives a Signer from the scheme seed S = H("leanSPHINCS" ‖ S_0).
func newSignerFromSeed(seed []byte) *Signer {
	pp := publicParamOf(seed)
	top := treeLevels(pp[:], seed, 2, 0)
	return &Signer{seed: seed, pp: pp, top: top, root: top[TopHeight][0]}
}

// PublicKey returns the encoded public key root ‖ P.
func (s *Signer) PublicKey() []byte {
	pk := make([]byte, PubKeySize)
	copy(pk[:N], s.root[:])
	copy(pk[N:], s.pp[:])
	return pk
}

// signLayer signs msg with the layer's one-time key and appends its tree path.
func (s *Signer) signLayer(layer int, idx uint32, msg []byte, levels [][]node) (layerSignature, error) {
	k := otsKeyOfIndex(layer, idx)
	counter, x, err := findCounter(s.pp[:], k, msg)
	if err != nil {
		return layerSignature{}, err
	}
	starts := chainStarts(s.pp[:], s.seed, k)
	sig := layerSignature{counter: counter, path: merklePath(levels, layerHeight[layer], k.leaf)}
	for i := 0; i < V; i++ {
		sig.values[i] = chain(s.pp[:], k, byte(i), 0, x[i], starts[i])
	}
	return sig, nil
}

// Sign signs a 32-byte message.
func (s *Signer) Sign(m []byte) ([]byte, error) {
	if len(m) != MessageLen {
		return nil, ErrInvalidMessageLen
	}
	pp, seed := s.pp[:], s.seed
	rho := randomizer(pp, seed, m)
	d := messageDigest(pp, m, rho)
	idx := digestIndex(d[:])
	leaves := digestLeaves(d[:])

	sig := &signature{rho: rho}
	forsKey := make([]byte, 0, ForsTrees*2*N)
	for k := 0; k < ForsTrees; k++ {
		kappa := byte(k)
		levels := forsLevels(pp, seed, idx, kappa)
		leaf := leaves[k]
		for lev := 0; lev < ForsHeight; lev++ {
			sig.fors[k].path[lev] = levels[lev][(leaf>>uint(lev))^1]
		}
		sig.fors[k].secret = forsSecret(pp, seed, idx, kappa, leaf)
		forsKey = append(forsKey, levels[ForsHeight-1][0][:]...)
		forsKey = append(forsKey, levels[ForsHeight-1][1][:]...)
	}

	bottomKey := otsKeyOfIndex(0, idx)
	middleKey := otsKeyOfIndex(1, idx)
	bottomLevels := treeLevels(pp[:], seed, 0, bottomKey.tree)
	middleLevels := treeLevels(pp[:], seed, 1, middleKey.tree)

	bottom, err := s.signLayer(0, idx, forsKey, bottomLevels)
	if err != nil {
		return nil, err
	}
	middle, err := s.signLayer(1, idx, bottomLevels[LowerHeight][0][:], middleLevels)
	if err != nil {
		return nil, err
	}
	top, err := s.signLayer(2, idx, middleLevels[LowerHeight][0][:], s.top)
	if err != nil {
		return nil, err
	}
	sig.layers = [Layers]layerSignature{bottom, middle, top}
	out := sig.encode()
	// Self-check, as the reference signer does before output.
	if !Verify(s.PublicKey(), m, out) {
		return nil, errors.New("leansphincs: signature self-check failed")
	}
	return out, nil
}

// findCounter returns the least counter whose encoding is a codeword, with its digits.
// The counter is encoded into a reused buffer: a signature grinds about 14,700
// counters per layer, so this path should not allocate per attempt.
func findCounter(pp []byte, k otsKey, msg []byte) (uint32, []byte, error) {
	a := addrEncoding(k)
	var cBuf [CounterLen]byte
	for c := uint32(0); ; c++ {
		binary.LittleEndian.PutUint32(cBuf[:], c)
		if x := codeword(th(pp, a, msg, cBuf[:])); x != nil {
			return c, x, nil
		}
		if c == ^uint32(0) {
			return 0, nil, fmt.Errorf("%w: layer %d", ErrNoCounter, k.layer)
		}
	}
}

// KeyGen returns the encoded public key of a 32-byte seed S_0.
func KeyGen(seed0 []byte) ([]byte, error) {
	s, err := NewSigner(seed0)
	if err != nil {
		return nil, err
	}
	return s.PublicKey(), nil
}
