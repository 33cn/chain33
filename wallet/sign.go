// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	"github.com/33cn/chain33/types"
)

// signTxRaw signs tx and verifies the signature has the size the driver reports.
// It does not update the PQ usage counter; the caller uses signTx for signatures
// that are returned or broadcast, and signTxRaw for throw-away fee estimation.
func signTxRaw(tx *types.Transaction, signID int32, priv crypto.PrivKey) error {
	if err := tx.SignTx(signID, priv); err != nil {
		walletlog.Error("sign transaction", "ty", signID, "chainID", tx.ChainID, "err", err)
		return err
	}
	if err := checkTxSignatureSize(tx, signID); err != nil {
		walletlog.Error("sign transaction", "ty", signID, "chainID", tx.ChainID, "err", err)
		return err
	}
	return nil
}

// signTx signs tx and records a successful leanSPHINCS signature against the
// sender's pq-v2 address. The node rejects a malformed signature, so the wallet
// returns the error before the transaction can be broadcast.
func (wallet *Wallet) signTx(tx *types.Transaction, signID int32, priv crypto.PrivKey) error {
	if err := signTxRaw(tx, signID, priv); err != nil {
		return err
	}
	return wallet.recordPQSignature(tx)
}

// signTxGroupMember signs one member of a transaction group and applies the same
// signature and usage-count handling as signTx.
func (wallet *Wallet) signTxGroupMember(group *types.Transactions, index int, signID int32, priv crypto.PrivKey) error {
	txs := group.GetTxs()
	if index < 0 || index >= len(txs) {
		return types.ErrIndex
	}
	return wallet.signTx(txs[index], signID, priv)
}

// signTxGroupMemberRaw is signTxGroupMember without PQ usage accounting, for a
// trial signature that is discarded or only used after an explicit record.
func signTxGroupMemberRaw(group *types.Transactions, index int, signID int32, priv crypto.PrivKey) error {
	txs := group.GetTxs()
	if index < 0 || index >= len(txs) {
		return types.ErrIndex
	}
	return signTxRaw(txs[index], signID, priv)
}

// pqSignWarnThreshold is the CIP-002 2^30 per-key signature budget at which the
// wallet starts reminding its user to rotate the key.
const pqSignWarnThreshold = uint64(leansphincs.MaxSignatures) * 9 / 10

// pqSignCountUnknown is persisted for a PQ key whose historical signature
// usage cannot be recovered, for example a key restored from a seed or an old
// backup that predates the signature counter.
const pqSignCountUnknown = "unknown"

// PQSignUsage reports the persisted signature budget state of a pq-v2 address.
type PQSignUsage struct {
	Addr           string
	Count          uint64
	Limit          uint64
	WarnThreshold  uint64
	RotationNeeded bool
	Unknown        bool
}

// pqSignUsageImport is the usage carried by a backup record. known=false means
// the record did not contain a trustworthy counter.
type pqSignUsageImport struct {
	known bool
	count uint64
}

// recordPQSignature increments and persists the per-key signature counter for a
// successful leanSPHINCS signature. Legacy signatures are not counted.
func (wallet *Wallet) recordPQSignature(tx *types.Transaction) error {
	sig := tx.GetSignature()
	if sig == nil || types.ExtractCryptoID(sig.Ty) != leansphincs.ID {
		return nil
	}
	if wallet.walletStore == nil {
		// Some unit tests construct a partial Wallet for signing only.
		return nil
	}
	addr := tx.From()
	wallet.pqSignMu.Lock()
	defer wallet.pqSignMu.Unlock()
	count, known, err := wallet.readPQSignCount(addr)
	if err != nil {
		return err
	}
	if !known {
		walletlog.Warn("leansphincs signature usage is unknown for this restored or imported key; rotate the pq key",
			"addr", addr)
		return nil
	}
	count++
	if err := wallet.walletStore.Set(CalcPQSignCountKey(addr), []byte(strconv.FormatUint(count, 10))); err != nil {
		return err
	}
	limit := uint64(leansphincs.MaxSignatures)
	if count >= pqSignWarnThreshold {
		walletlog.Warn("leansphincs signature budget near rotation limit; rotate the pq key",
			"addr", addr, "count", count, "limit", limit)
	}
	return nil
}

// readPQSignCount returns the persisted count and whether it is trustworthy.
// A missing counter is fresh for an address the wallet does not manage, but is
// unknown for an existing account (for example a stage-A or restored key).
func (wallet *Wallet) readPQSignCount(addr string) (uint64, bool, error) {
	value, err := wallet.walletStore.Get(CalcPQSignCountKey(addr))
	if err != nil || len(value) == 0 {
		if err != nil && !errors.Is(err, types.ErrNotFound) {
			return 0, false, err
		}
		if _, accountErr := wallet.walletStore.GetAccountByAddr(addr); accountErr == nil {
			return 0, false, nil
		}
		return 0, true, nil
	}
	if string(value) == pqSignCountUnknown {
		return 0, false, nil
	}
	count, err := strconv.ParseUint(string(value), 10, 64)
	return count, true, err
}

// GetPQSignUsage returns the persisted per-key signature count and the rotation
// reminder state for a pq-v2 address.
func (wallet *Wallet) GetPQSignUsage(addr string) (*PQSignUsage, error) {
	wallet.pqSignMu.Lock()
	defer wallet.pqSignMu.Unlock()
	var count uint64
	known := true
	var err error
	if wallet.walletStore != nil {
		count, known, err = wallet.readPQSignCount(addr)
	}
	if err != nil {
		return nil, err
	}
	return &PQSignUsage{
		Addr:           addr,
		Count:          count,
		Limit:          uint64(leansphincs.MaxSignatures),
		WarnThreshold:  pqSignWarnThreshold,
		RotationNeeded: !known || count >= pqSignWarnThreshold,
		Unknown:        !known,
	}, nil
}

// applyPQSignUsageImport records usage carried by an import. accountExisted is
// true when the key was already in this wallet: a direct duplicate import must
// not overwrite a known counter, and a stale backup must never lower it.
func (wallet *Wallet) applyPQSignUsageImport(addr string, usage *pqSignUsageImport, accountExisted bool) error {
	wallet.pqSignMu.Lock()
	defer wallet.pqSignMu.Unlock()
	key := CalcPQSignCountKey(addr)
	value, err := wallet.walletStore.Get(key)
	hasCurrent := err == nil && len(value) > 0
	if err != nil && !errors.Is(err, types.ErrNotFound) {
		return err
	}
	if accountExisted {
		if usage == nil {
			return nil
		}
		if !hasCurrent {
			// An existing account without a counter has unknown history; a
			// backup record cannot turn that into a trustworthy count.
			return wallet.walletStore.Set(key, []byte(pqSignCountUnknown))
		}
		if !usage.known || string(value) == pqSignCountUnknown {
			return nil
		}
		current, parseErr := strconv.ParseUint(string(value), 10, 64)
		if parseErr != nil {
			return parseErr
		}
		if current >= usage.count {
			return nil
		}
		return wallet.walletStore.Set(key, []byte(strconv.FormatUint(usage.count, 10)))
	}
	if usage == nil || !usage.known {
		return wallet.walletStore.Set(key, []byte(pqSignCountUnknown))
	}
	return wallet.walletStore.Set(key, []byte(strconv.FormatUint(usage.count, 10)))
}

// initializeSeedPQSignUsage initializes the counter for a PQ account created
// from the wallet seed. Only a seed generated in this wallet starts at zero;
// a restored/imported seed has unknown history and must warn about rotation.
func (wallet *Wallet) initializeSeedPQSignUsage(addr string) error {
	wallet.pqSignMu.Lock()
	defer wallet.pqSignMu.Unlock()
	key := CalcPQSignCountKey(addr)
	value, err := wallet.walletStore.Get(key)
	if err == nil && len(value) > 0 {
		return nil
	}
	if err != nil && !errors.Is(err, types.ErrNotFound) {
		return err
	}
	knownFresh := false
	if marker, markerErr := wallet.walletStore.Get([]byte(keyPQSeedUsageKnown)); markerErr == nil {
		knownFresh = string(marker) == "1"
	}
	if knownFresh {
		return wallet.walletStore.Set(key, []byte("0"))
	}
	return wallet.walletStore.Set(key, []byte(pqSignCountUnknown))
}

// checkTxSignatureSize rejects a leanSPHINCS signature whose length differs from the
// fixed CIP-002 signature size. Legacy drivers have variable-length or no fixed size
// (for example ECDSA DER signatures), so only the PQ driver is checked here; SignTx
// already rejects an empty signature for every driver.
func checkTxSignatureSize(tx *types.Transaction, signID int32) error {
	sig := tx.GetSignature()
	if sig == nil {
		return fmt.Errorf("missing signature for ty=%d chainID=%d: %w", signID, tx.ChainID, crypto.ErrSign)
	}
	if types.ExtractCryptoID(signID) != leansphincs.ID {
		return nil
	}
	if got := len(sig.GetSignature()); got != leansphincs.SigSize {
		return fmt.Errorf("signature length=%d, want %d for ty=%d chainID=%d: %w",
			got, leansphincs.SigSize, signID, tx.ChainID, crypto.ErrSign)
	}
	return nil
}
