// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"fmt"

	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	"github.com/33cn/chain33/types"
)

// signTx signs tx and verifies the signature has the size the driver reports. The
// node rejects a malformed signature, so the wallet must return the error before the
// transaction can be broadcast. The signing type, chain ID and error are logged for
// diagnosis.
func signTx(tx *types.Transaction, signID int32, priv crypto.PrivKey) error {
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

// signTxGroupMember signs one member of a transaction group and applies the same
// signature-size check as signTx.
func signTxGroupMember(group *types.Transactions, index int, signID int32, priv crypto.PrivKey) error {
	txs := group.GetTxs()
	if index < 0 || index >= len(txs) {
		return types.ErrIndex
	}
	return signTx(txs[index], signID, priv)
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
