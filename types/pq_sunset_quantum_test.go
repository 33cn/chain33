// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"errors"
	"sync"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/stretchr/testify/require"
)

const testQuantumSafeCryptoID int32 = 4003

var registerQuantumSafeTestOnce sync.Once

// quantumSafeTestCrypto stands in for a future quantum-safe driver. It only
// declares the capability; the signature check itself is not exercised here.
type quantumSafeTestCrypto struct{}

func (quantumSafeTestCrypto) GenKey() (crypto.PrivKey, error) {
	return nil, errors.New("unsupported")
}

func (quantumSafeTestCrypto) SignatureFromBytes([]byte) (crypto.Signature, error) {
	return nil, errors.New("unsupported")
}

func (quantumSafeTestCrypto) PrivKeyFromBytes([]byte) (crypto.PrivKey, error) {
	return nil, errors.New("unsupported")
}

func (quantumSafeTestCrypto) PubKeyFromBytes([]byte) (crypto.PubKey, error) {
	return nil, errors.New("unsupported")
}

func (quantumSafeTestCrypto) Validate(_, _, _ []byte) error { return nil }

func (quantumSafeTestCrypto) IsQuantumSafe() bool { return true }

func TestQuantumSunsetAcceptsAnyQuantumSafeDriver(t *testing.T) {
	registerQuantumSafeTestOnce.Do(func() {
		crypto.Register("testQuantumSafe", quantumSafeTestCrypto{}, crypto.WithRegOptionTypeID(testQuantumSafeCryptoID))
	})
	cfg := newNonLocalQuantumTestConfig()
	cfg.SetFork(ForkQuantumSunset, 10)

	tx := &Transaction{
		Execer:    []byte("coins"),
		Signature: &Signature{Ty: EncodeSignID(testQuantumSafeCryptoID, address.GetDefaultAddressID())},
	}
	require.NoError(t, tx.Check(cfg, 10, 0, 0),
		"the sunset gate must accept any driver that declares itself quantum-safe")
}
