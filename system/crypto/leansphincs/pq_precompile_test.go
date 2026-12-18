// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"testing"

	spx "github.com/33cn/chain33/system/crypto/leansphincs/leansphincs"
	"github.com/stretchr/testify/require"
)

func TestVerifyPrecompileLayout(t *testing.T) {
	seed := make([]byte, SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	signer, err := spx.NewSigner(seed)
	require.NoError(t, err)
	pk := signer.PublicKey()
	msg := make([]byte, MessageSize)
	for i := range msg {
		msg[i] = byte(100 + i)
	}
	sig, err := signer.Sign(msg)
	require.NoError(t, err)
	input := make([]byte, 0, PrecompileInputSize)
	input = append(input, pk...)
	input = append(input, msg...)
	input = append(input, sig...)
	require.Len(t, input, 7804)
	require.True(t, VerifyPrecompile(input))

	tampered := append([]byte(nil), input...)
	tampered[PubKeySize] ^= 1
	require.False(t, VerifyPrecompile(tampered))
	require.False(t, VerifyPrecompile(input[:len(input)-1]))
	require.False(t, VerifyPrecompile(nil))
}
