// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"bytes"
	"crypto/sha256"
	"sync"

	"github.com/golang/protobuf/proto"
)

// ParaTxIndexBuilder builds the para tx index of one main chain block.
//
// The index describes, for every para chain title in the block, where each
// para cross tx sits in the block, what its action type is and, for the
// actions that are actually executed, the full transaction. It is written to
// the local db next to the block and lets the executor of a later cross chain
// transaction rebuild that block's para transactions without reading the
// block body, which on a sharded node is no longer stored locally.
//
// The block body alone is not enough to build the index: which para txs count
// is decided by the dapp that owns them, so the builder is registered by that
// dapp (see RegParaTxIndexBuilder). chain33 itself only stores and serves what
// the builder returns.
type ParaTxIndexBuilder func(cfg *Chain33Config, detail *BlockDetail) ([]*HeightParaIndex, error)

var (
	paraTxIndexBuilderMu sync.RWMutex
	paraTxIndexBuilder   ParaTxIndexBuilder
)

// RegParaTxIndexBuilder registers the para tx index builder.
// A block is saved without any index when no builder is registered.
//
// Registering a non-nil builder while one is already registered panics.
// Registering nil only resets the builder for tests. Call it during init,
// before the chain starts: the builder is read concurrently while blocks are
// saved.
func RegParaTxIndexBuilder(builder ParaTxIndexBuilder) {
	paraTxIndexBuilderMu.Lock()
	defer paraTxIndexBuilderMu.Unlock()
	if paraTxIndexBuilder != nil && builder != nil {
		panic("para tx index builder already registered")
	}
	paraTxIndexBuilder = builder
}

// GetParaTxIndexBuilder returns the registered para tx index builder, nil when
// none is registered.
func GetParaTxIndexBuilder() ParaTxIndexBuilder {
	paraTxIndexBuilderMu.RLock()
	defer paraTxIndexBuilderMu.RUnlock()
	return paraTxIndexBuilder
}

// BuildParaTxIndex builds the para tx index of the block.
// It returns no index when no builder is registered, and there is no backfill:
// blocks saved before a builder was registered get no index.
func BuildParaTxIndex(cfg *Chain33Config, detail *BlockDetail) ([]*HeightParaIndex, error) {
	builder := GetParaTxIndexBuilder()
	if builder == nil {
		return nil, nil
	}
	return builder(cfg, detail)
}

// CalcParaTxIndexDigest computes the integrity digest of the index content.
// The digest covers every field of the index except Digest itself, encoded
// deterministically with types.Encode, and hashed with sha256.
// The algorithm and the covered field set form a persisted contract: changing
// either invalidates already stored index rows.
// The input is not modified; a nil index yields nil.
func CalcParaTxIndexDigest(index *HeightParaIndex) []byte {
	if index == nil {
		return nil
	}
	clone, ok := proto.Clone(index).(*HeightParaIndex)
	if !ok {
		return nil
	}
	clone.Digest = nil
	sum := sha256.Sum256(Encode(clone))
	return sum[:]
}

// VerifyParaTxIndexDigest reports whether the digest stored in the index
// matches its content. An index without a digest is invalid.
func VerifyParaTxIndexDigest(index *HeightParaIndex) bool {
	if index == nil || len(index.Digest) == 0 {
		return false
	}
	return bytes.Equal(index.Digest, CalcParaTxIndexDigest(index))
}
