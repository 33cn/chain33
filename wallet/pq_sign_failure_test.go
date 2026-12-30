// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"errors"
	"testing"

	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// shortSigPriv produces a signature shorter than the driver reports. The wallet
// must reject it before the transaction is sent to the node.
type shortSigPriv struct{}

func (shortSigPriv) Bytes() []byte                { return []byte{1} }
func (shortSigPriv) Sign([]byte) crypto.Signature { return shortSig{1} }
func (shortSigPriv) PubKey() crypto.PubKey        { return shortSigPub{1} }
func (shortSigPriv) Equals(crypto.PrivKey) bool   { return false }

type shortSigPub []byte

func (p shortSigPub) Bytes() []byte                           { return p }
func (shortSigPub) KeyString() string                         { return "short" }
func (shortSigPub) VerifyBytes([]byte, crypto.Signature) bool { return false }
func (p shortSigPub) Equals(crypto.PubKey) bool               { return false }

type shortSig []byte

func (s shortSig) Bytes() []byte                { return s }
func (s shortSig) IsZero() bool                 { return len(s) == 0 }
func (s shortSig) String() string               { return string(s) }
func (s shortSig) Equals(crypto.Signature) bool { return false }

// TestSendTransactionRejectsShortPQCryptoSignature checks that a signature whose
// length does not match the driver's reported size stops the wallet before SendTx.
func TestSendTransactionRejectsShortPQCryptoSignature(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	wallet, _, api := newPQTestWallet(t, cfg)
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: 100000}, nil)
	api.On("SendTx", mock.Anything).Return(&types.Reply{IsOk: true}, nil)

	_, err := wallet.sendTransaction(&types.ReqString{Data: "pq"}, []byte("coins"), shortSigPriv{},
		types.PQAddressID, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu")
	require.True(t, errors.Is(err, crypto.ErrSign), "sendTransaction error=%v, want ErrSign", err)
	api.AssertNotCalled(t, "SendTx", mock.Anything)
}
