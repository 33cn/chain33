// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"encoding/binary"
	"fmt"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/common/crypto/sha3"
)

// The CIP-002 post-quantum sign type. leanSPHINCS-layered is crypto ID 262 and the
// pq-v2 address format is address ID 5; the canonical signature type is their
// EncodeSignID combination. The leanSPHINCS driver accepts only this address type
// through crypto.SignTyBinder, so a signature cannot derive a legacy
// address from the same public key.
const (
	// PQCryptoID is the leanSPHINCS crypto ID reserved by CIP-002.
	PQCryptoID int32 = 262
	// PQAddressID is the pq-v2 address ID reserved by CIP-002.
	PQAddressID int32 = 5
	// The config keys of the crypto and address drivers. They are repeated here so
	// the chain configuration can validate the pair without importing system drivers.
	pqCryptoDriverName  = "leansphincs"
	pqAddressDriverName = "pq"
	pqExecName          = "pq"

	// pqTxDomain is the CIP-002 transaction domain separation tag.
	pqTxDomain = "C33-PQ-TX-v1"
)

// PQTxMsg returns the 32-byte message a CIP-002 PQ transaction signs:
// keccak256("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes).
// Binding Ty and chainID into the signed message is what stops a PQ signature
// from being replayed under another address type or on another chain.
func PQTxMsg(signID, chainID int32, unsignedTx []byte) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(PQTxPreimage(signID, chainID, unsignedTx))
	var out [32]byte
	h.Sum(out[:0])
	return out[:]
}

// PQTxPreimage returns the CIP-002 transaction signing preimage
// ("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes). The crypto
// driver hashes its input, so transaction signing and verification hand the driver
// this preimage rather than the 32-byte PQTxMsg digest.
func PQTxPreimage(signID, chainID int32, unsignedTx []byte) []byte {
	var prefix [8]byte
	binary.LittleEndian.PutUint32(prefix[:4], uint32(signID))
	binary.LittleEndian.PutUint32(prefix[4:], uint32(chainID))
	out := make([]byte, 0, len(pqTxDomain)+len(prefix)+len(unsignedTx))
	out = append(out, pqTxDomain...)
	out = append(out, prefix[:]...)
	out = append(out, unsignedTx...)
	return out
}

// applyQuantumForkActivation wires the governance ForkQuantumV1 height into the
// crypto and address enable heights. A chain that configures the fork does not
// have to repeat the two stage-A local switches. Only when both stage-A controls
// were already consistently enabled at the same earlier height do we preserve
// that height so historical PQ transactions remain verifiable on replay/resync;
// all other configurations activate both drivers at the fork height. When
// [crypto] enableTypes was left empty (meaning every default-enabled driver),
// the list is materialised with all currently registered drivers except "none"
// plus the default-disabled leanSPHINCS driver. The pq executor itself is
// always activated at ForkQuantumV1, never at the earlier driver-only height.
func (c *Chain33Config) applyQuantumForkActivation() {
	if c == nil || c.mcfg == nil || c.forks == nil {
		return
	}
	v1 := c.GetFork(ForkQuantumV1)
	if v1 == MaxHeight {
		c.forks.SetDappFork(pqExecName, "Enable", MaxHeight)
		return
	}
	if c.mcfg.Crypto == nil {
		c.mcfg.Crypto = &crypto.Config{}
	}
	cryptoWasEnabled := false
	for _, name := range c.mcfg.Crypto.EnableTypes {
		if name == pqCryptoDriverName {
			cryptoWasEnabled = true
			break
		}
	}
	cryptoStageHeight := int64(-1)
	if cryptoWasEnabled {
		existing, ok := c.mcfg.Crypto.EnableHeight[pqCryptoDriverName]
		if !ok {
			// crypto.Init defaults an explicitly listed driver to height 0.
			existing = 0
		}
		if existing >= 0 {
			cryptoStageHeight = existing
		}
	}
	addressStageHeight := int64(-1)
	if c.mcfg.Address != nil {
		if existing, ok := c.mcfg.Address.EnableHeight[pqAddressDriverName]; ok {
			addressStageHeight = existing
		}
	}
	activationHeight := v1
	if cryptoStageHeight >= 0 && cryptoStageHeight == addressStageHeight && cryptoStageHeight < v1 {
		activationHeight = cryptoStageHeight
	}
	if len(c.mcfg.Crypto.EnableTypes) == 0 {
		names, _ := crypto.GetCryptoList()
		enable := make([]string, 0, len(names)+1)
		hasLean := false
		for _, name := range names {
			if name == "none" {
				continue
			}
			if name == pqCryptoDriverName {
				hasLean = true
			}
			enable = append(enable, name)
		}
		if !hasLean {
			enable = append(enable, pqCryptoDriverName)
		}
		c.mcfg.Crypto.EnableTypes = enable
	} else {
		hasLean := false
		for _, name := range c.mcfg.Crypto.EnableTypes {
			if name == pqCryptoDriverName {
				hasLean = true
				break
			}
		}
		if !hasLean {
			c.mcfg.Crypto.EnableTypes = append(c.mcfg.Crypto.EnableTypes, pqCryptoDriverName)
		}
	}
	if c.mcfg.Crypto.EnableHeight == nil {
		c.mcfg.Crypto.EnableHeight = make(map[string]int64)
	}
	c.mcfg.Crypto.EnableHeight[pqCryptoDriverName] = activationHeight
	if c.mcfg.Address == nil {
		c.mcfg.Address = &address.Config{}
	}
	if c.mcfg.Address.EnableHeight == nil {
		c.mcfg.Address.EnableHeight = make(map[string]int64)
	}
	c.mcfg.Address.EnableHeight[pqAddressDriverName] = activationHeight
	c.forks.SetDappFork(pqExecName, "Enable", v1)
	ensureAllowUserExec(pqExecName)
}

// ensureAllowUserExec makes sure name is accepted by IsAllowExecName. initForkConfig
// rebuilds AllowUserExec from the configured [fork.sub.*] sections only, so a chain
// with DisableForkCheck=true that configures ForkQuantumV1 without [fork.sub.pq]
// would otherwise keep pq out of the allowlist and reject every pq transaction
// with ErrExecNameNotAllow even though the executor is active at that height.
func ensureAllowUserExec(name string) {
	for i := range AllowUserExec {
		if string(AllowUserExec[i]) == name {
			return
		}
	}
	AllowUserExec = append(AllowUserExec, []byte(name))
}

// CheckPQConfig validates the Quantum fork height ordering and returns an error
// when the leanSPHINCS crypto driver and the pq-v2 address driver are not enabled
// together at the same height. The crypto and address enable heights are separate
// local settings; enabling only the signature driver would let verification accept
// a PQ sender whose address format is still disabled.
func (c *Chain33Config) CheckPQConfig() error {
	if c == nil || c.mcfg == nil {
		return nil
	}
	if err := c.checkQuantumForkConfig(); err != nil {
		return err
	}
	cryptoEnabled := false
	cryptoHeight := int64(0)
	if cfg := c.mcfg.Crypto; cfg != nil {
		for _, name := range cfg.EnableTypes {
			if name == pqCryptoDriverName {
				cryptoEnabled = true
				break
			}
		}
		if h, ok := cfg.EnableHeight[pqCryptoDriverName]; ok {
			cryptoHeight = h
		}
	}
	if cryptoHeight < 0 {
		cryptoEnabled = false
	}
	addressHeight := int64(-1)
	if cfg := c.mcfg.Address; cfg != nil {
		if h, ok := cfg.EnableHeight[pqAddressDriverName]; ok {
			addressHeight = h
		}
	}
	addressEnabled := addressHeight >= 0
	switch {
	case cryptoEnabled && !addressEnabled:
		return fmt.Errorf("crypto driver %q is enabled at height %d but address driver %q is disabled",
			pqCryptoDriverName, cryptoHeight, pqAddressDriverName)
	case !cryptoEnabled && addressEnabled:
		return fmt.Errorf("address driver %q is enabled at height %d but crypto driver %q is not enabled",
			pqAddressDriverName, addressHeight, pqCryptoDriverName)
	case cryptoEnabled && cryptoHeight != addressHeight:
		return fmt.Errorf("crypto driver %q is enabled at height %d, address driver %q at height %d; they must match",
			pqCryptoDriverName, cryptoHeight, pqAddressDriverName, addressHeight)
	}
	return nil
}

// checkQuantumForkConfig rejects height combinations that make the new fork
// family self-contradictory, such as a sunset without the PQ executor or an
// enrollment window that closes before the executor exists.
func (c *Chain33Config) checkQuantumForkConfig() error {
	if c == nil || c.forks == nil {
		return nil
	}
	v1 := c.GetFork(ForkQuantumV1)
	enrollClose := c.GetFork(ForkQuantumEnrollClose)
	sunset := c.GetFork(ForkQuantumSunset)
	if v1 == MaxHeight {
		if enrollClose != MaxHeight || sunset != MaxHeight {
			return fmt.Errorf("ForkQuantumEnrollClose and ForkQuantumSunset require ForkQuantumV1 to be enabled")
		}
		return nil
	}
	if sunset != MaxHeight && sunset <= v1 {
		return fmt.Errorf("ForkQuantumSunset (%d) must be greater than ForkQuantumV1 (%d)", sunset, v1)
	}
	if enrollClose != MaxHeight {
		if enrollClose <= v1 {
			return fmt.Errorf("ForkQuantumEnrollClose (%d) must be greater than ForkQuantumV1 (%d)", enrollClose, v1)
		}
		if sunset != MaxHeight && enrollClose > sunset {
			return fmt.Errorf("ForkQuantumEnrollClose (%d) must not be greater than ForkQuantumSunset (%d)", enrollClose, sunset)
		}
	}
	return nil
}
