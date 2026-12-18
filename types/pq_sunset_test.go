// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"strings"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/stretchr/testify/require"
)

func newNonLocalQuantumTestConfig() *Chain33Config {
	// Title="local" maps every fork to zero in tests; use a non-local title so the
	// registered defaults are visible.
	cfgstring := strings.Replace(GetDefaultCfgstring(), `Title="local"`, `Title="chain33"`, 1)
	return NewChain33Config(cfgstring)
}

func TestQuantumForksDefaultOff(t *testing.T) {
	cfg := newNonLocalQuantumTestConfig()
	require.Equal(t, int64(MaxHeight), cfg.GetFork(ForkQuantumV1))
	require.Equal(t, int64(MaxHeight), cfg.GetFork(ForkQuantumEnrollClose))
	require.Equal(t, int64(MaxHeight), cfg.GetFork(ForkQuantumSunset))
	require.False(t, cfg.IsFork(0, ForkQuantumV1))
	require.False(t, cfg.IsFork(0, ForkQuantumEnrollClose))
	require.False(t, cfg.IsFork(MaxHeight-1, ForkQuantumSunset))

	// The local unit-test config maps every fork to zero, except the CIP-002
	// forks: enabling the sunset there would silently reject legacy test
	// transactions across the repository.
	local := NewChain33Config(GetDefaultCfgstring())
	require.Equal(t, int64(MaxHeight), local.GetFork(ForkQuantumV1))
	require.Equal(t, int64(MaxHeight), local.GetFork(ForkQuantumEnrollClose))
	require.Equal(t, int64(MaxHeight), local.GetFork(ForkQuantumSunset))
}

func TestQuantumSunsetRejectsLegacySignature(t *testing.T) {
	cfg := newNonLocalQuantumTestConfig()
	cfg.SetFork(ForkQuantumSunset, 10)

	legacy := &Transaction{
		Execer:    []byte("coins"),
		Signature: &Signature{Ty: EncodeSignID(SECP256K1, address.GetDefaultAddressID())},
	}
	require.ErrorIs(t, legacy.Check(cfg, 10, 0, 0), ErrQuantumSunset)
	require.NoError(t, legacy.Check(cfg, 9, 0, 0), "the fork must not change pre-activation replay")

	noSignature := &Transaction{Execer: []byte("coins")}
	require.ErrorIs(t, noSignature.Check(cfg, 10, 0, 0), ErrQuantumSunset)

	// Only the canonical leanSPHINCS sign type survives the sunset. A PQ crypto
	// id relabelled with a legacy address id must not slip through.
	pq := &Transaction{
		Execer:    []byte("coins"),
		Signature: &Signature{Ty: EncodeSignID(PQCryptoID, PQAddressID)},
	}
	require.NoError(t, pq.Check(cfg, 10, 0, 0))
	relabelled := &Transaction{
		Execer:    []byte("coins"),
		Signature: &Signature{Ty: EncodeSignID(PQCryptoID, address.GetDefaultAddressID())},
	}
	require.ErrorIs(t, relabelled.Check(cfg, 10, 0, 0), ErrQuantumSunset)
}

func TestQuantumV1ActivatesPQDrivers(t *testing.T) {
	raw := ReadFile("testdata/chain33.toml")
	raw = strings.Replace(raw, "ForkQuantumV1=-1", "ForkQuantumV1=7", 1)
	cfg := NewChain33Config(raw)
	require.Equal(t, int64(7), cfg.GetModuleConfig().Crypto.EnableHeight["leansphincs"])
	require.Equal(t, int64(7), cfg.GetModuleConfig().Address.EnableHeight["pq"])
	found := false
	for _, name := range cfg.GetModuleConfig().Crypto.EnableTypes {
		if name == "leansphincs" {
			found = true
		}
	}
	require.True(t, found, "enableTypes must include leansphincs so the default-disabled driver is enabled")
	require.NoError(t, cfg.CheckPQConfig())
}
