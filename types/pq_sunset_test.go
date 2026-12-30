// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"strings"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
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
	require.Equal(t, int64(MaxHeight), cfg.GetDappFork("pq", "Enable"))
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
	require.Equal(t, int64(MaxHeight), local.GetDappFork("pq", "Enable"))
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

func TestTransactionCheckAllowsNilConfig(t *testing.T) {
	tx := &Transaction{Execer: []byte("coins")}
	require.NotPanics(t, func() {
		require.NoError(t, tx.Check(nil, 0, 0, 0))
	})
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

func TestQuantumV1PreservesEarlierStageAEnableHeight(t *testing.T) {
	cfg := newNonLocalQuantumTestConfig()
	cfg.mcfg.Crypto = &crypto.Config{
		EnableTypes:  []string{pqCryptoDriverName},
		EnableHeight: map[string]int64{pqCryptoDriverName: 0},
	}
	cfg.mcfg.Address = &address.Config{
		EnableHeight: map[string]int64{pqAddressDriverName: 0},
	}
	cfg.SetFork(ForkQuantumV1, 100000)
	cfg.applyQuantumForkActivation()

	require.Equal(t, int64(0), cfg.mcfg.Crypto.EnableHeight[pqCryptoDriverName],
		"a historical PQ block before ForkQuantumV1 must still find the driver enabled")
	require.Equal(t, int64(0), cfg.mcfg.Address.EnableHeight[pqAddressDriverName])
	require.Equal(t, int64(100000), cfg.GetDappFork("pq", "Enable"),
		"the pq executor must not activate before ForkQuantumV1 via the earlier stage-A driver switch")
}

func TestQuantumV1UsesEarlierForkHeightOrActivatesDisabledDrivers(t *testing.T) {
	cfg := newNonLocalQuantumTestConfig()
	cfg.mcfg.Crypto = &crypto.Config{
		EnableTypes: []string{pqCryptoDriverName},
		EnableHeight: map[string]int64{
			pqCryptoDriverName: 1000,
		},
	}
	cfg.mcfg.Address = &address.Config{
		EnableHeight: map[string]int64{pqAddressDriverName: 1000},
	}
	cfg.SetFork(ForkQuantumV1, 500)
	cfg.applyQuantumForkActivation()
	require.Equal(t, int64(500), cfg.mcfg.Crypto.EnableHeight[pqCryptoDriverName])
	require.Equal(t, int64(500), cfg.mcfg.Address.EnableHeight[pqAddressDriverName])

	cfg = newNonLocalQuantumTestConfig()
	cfg.mcfg.Crypto = &crypto.Config{
		EnableTypes: []string{"secp256k1"},
		EnableHeight: map[string]int64{
			pqCryptoDriverName: -1,
			"secp256k1":        0,
		},
	}
	cfg.mcfg.Address = &address.Config{
		EnableHeight: map[string]int64{pqAddressDriverName: -1},
	}
	cfg.SetFork(ForkQuantumV1, 500)
	cfg.applyQuantumForkActivation()
	require.Equal(t, int64(500), cfg.mcfg.Crypto.EnableHeight[pqCryptoDriverName])
	require.Equal(t, int64(500), cfg.mcfg.Address.EnableHeight[pqAddressDriverName])
}

func TestQuantumV1AlignsEquivalentStageASettings(t *testing.T) {
	cfg := newNonLocalQuantumTestConfig()
	cfg.mcfg.Crypto = &crypto.Config{EnableTypes: []string{pqCryptoDriverName}}
	cfg.mcfg.Address = &address.Config{}
	cfg.SetFork(ForkQuantumV1, 100)
	cfg.applyQuantumForkActivation()
	require.Equal(t, int64(100), cfg.mcfg.Crypto.EnableHeight[pqCryptoDriverName],
		"only a consistent earlier stage-A pair is preserved; an incomplete one is activated at V1")
	require.Equal(t, int64(100), cfg.mcfg.Address.EnableHeight[pqAddressDriverName])
	require.NoError(t, cfg.CheckPQConfig())
}

func newQuantumForkCheckConfig() *Chain33Config {
	cfg := newNonLocalQuantumTestConfig()
	cfg.mcfg.Crypto = &crypto.Config{
		EnableTypes:  []string{pqCryptoDriverName},
		EnableHeight: map[string]int64{pqCryptoDriverName: 0},
	}
	cfg.mcfg.Address = &address.Config{
		EnableHeight: map[string]int64{pqAddressDriverName: 0},
	}
	return cfg
}

func TestCheckPQConfigRejectsInvalidQuantumForkHeights(t *testing.T) {
	cases := []struct {
		name        string
		v1          int64
		enrollClose int64
		sunset      int64
		wantErr     bool
	}{
		{name: "all disabled", v1: MaxHeight, enrollClose: MaxHeight, sunset: MaxHeight},
		{name: "sunset without v1", v1: MaxHeight, enrollClose: MaxHeight, sunset: 10, wantErr: true},
		{name: "enroll close without v1", v1: MaxHeight, enrollClose: 10, sunset: MaxHeight, wantErr: true},
		{name: "sunset equals v1", v1: 10, enrollClose: MaxHeight, sunset: 10, wantErr: true},
		{name: "enroll close equals v1", v1: 10, enrollClose: 10, sunset: MaxHeight, wantErr: true},
		{name: "enroll close after sunset", v1: 10, enrollClose: 30, sunset: 20, wantErr: true},
		{name: "enroll close at sunset", v1: 10, enrollClose: 20, sunset: 20},
		{name: "valid window", v1: 10, enrollClose: 20, sunset: 30},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newQuantumForkCheckConfig()
			cfg.SetFork(ForkQuantumV1, tc.v1)
			cfg.SetFork(ForkQuantumEnrollClose, tc.enrollClose)
			cfg.SetFork(ForkQuantumSunset, tc.sunset)
			err := cfg.CheckPQConfig()
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestLocalConfigHonorsExplicitQuantumFork(t *testing.T) {
	raw := MergeCfg(GetDefaultCfgstring(), ReadFile("../cmd/chain33/chain33.fork.toml"))
	raw = strings.Replace(raw, "ForkQuantumV1=-1", "ForkQuantumV1=10", 1)
	raw = strings.Replace(raw, "ForkQuantumV1 = -1", "ForkQuantumV1 = 10", 1)
	cfg := NewChain33Config(raw)
	require.Equal(t, int64(10), cfg.GetFork(ForkQuantumV1),
		"a local chain with an explicit fork section must not be forced back to MaxHeight")
	require.Equal(t, int64(10), cfg.GetModuleConfig().Crypto.EnableHeight[pqCryptoDriverName])
	require.Equal(t, int64(10), cfg.GetModuleConfig().Address.EnableHeight[pqAddressDriverName])
	require.Equal(t, int64(10), cfg.GetDappFork("pq", "Enable"))
	require.NoError(t, cfg.CheckPQConfig())
}

func TestLocalPartialForkSectionRequiresCompleteForkList(t *testing.T) {
	// An explicit [fork.system] on a local chain now goes through the full fork
	// check instead of the legacy all-zero shortcut. A partial pre-upgrade local
	// config must list the three Quantum keys and [fork.sub.pq] or fail at startup.
	raw := GetDefaultCfgstring() + "\n[fork.system]\nForkChainParamV1=0\n"
	require.Panics(t, func() { NewChain33Config(raw) })
}

func TestLocalPartialForkSectionWithDisabledCheckKeepsRegisteredDefaults(t *testing.T) {
	// With DisableForkCheck=true the missing-registration panic is skipped, but
	// unlisted forks keep their registered test-net heights instead of all-zero.
	raw := strings.Replace(GetDefaultCfgstring(), "Title=\"local\"",
		"Title=\"local\"\nDisableForkCheck=true", 1)
	raw += "\n[fork.system]\nForkQuantumV1=10\n"
	cfg := NewChain33Config(raw)
	require.Equal(t, int64(10), cfg.GetFork(ForkQuantumV1))
	require.Equal(t, int64(110000), cfg.GetFork("ForkChainParamV1"))
	// initForkConfig rebuilds AllowUserExec from [fork.sub.*] only; activating
	// ForkQuantumV1 must still keep pq allowed, otherwise every pq transaction
	// would be rejected with ErrExecNameNotAllow at the configured height.
	require.True(t, IsAllowExecName([]byte(pqExecName), []byte(pqExecName)),
		"ForkQuantumV1 must allow the pq exec name even without [fork.sub.pq]")
	require.True(t, IsAllowExecName([]byte(pqExecName), []byte("user.p.guodun.pq")),
		"the para-prefixed pq exec name resolves to the same real exec name")
}

func TestPQExecRejectedBeforeQuantumV1(t *testing.T) {
	cfg := newNonLocalQuantumTestConfig()
	require.Equal(t, int64(MaxHeight), cfg.GetFork(ForkQuantumV1))

	pq := &Transaction{Execer: []byte(pqExecName)}
	require.ErrorIs(t, pq.Check(cfg, 1, 0, 0), ErrActionNotSupport)
	para := &Transaction{Execer: []byte("user.p.guodun.pq")}
	require.ErrorIs(t, para.Check(cfg, 1, 0, 0), ErrActionNotSupport)

	cfg.SetFork(ForkQuantumV1, 10)
	require.NoError(t, pq.Check(cfg, 10, 0, 0))
	require.NoError(t, para.Check(cfg, 10, 0, 0))
	require.ErrorIs(t, pq.Check(cfg, 9, 0, 0), ErrActionNotSupport)
}
