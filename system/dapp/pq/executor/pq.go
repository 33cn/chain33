// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package executor implements the CIP-002 pq system executor: Enroll binds a
// leanSPHINCS public key to an old address, Rotate replaces that key with the
// authorization of the currently enrolled PQ key, and Migrate moves native
// coins from an enrolled old address to a pq-v2 address.
package executor

import (
	"bytes"
	"errors"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	dbm "github.com/33cn/chain33/common/db"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	drivers "github.com/33cn/chain33/system/dapp"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
)

var driverName = pqty.PQX

// Init registers the pq system executor at ForkQuantumV1.
func Init(name string, cfg *types.Chain33Config, _ []byte) {
	if name != driverName {
		panic("system dapp can't be rename")
	}
	drivers.Register(cfg, driverName, newPQ, cfg.GetFork(types.ForkQuantumV1))
	InitExecType()
}

// InitExecType initialises the reflected action dispatch table.
func InitExecType() {
	ety := types.LoadExecutorType(driverName)
	ety.InitFuncList(types.ListMethod(&PQ{}))
}

// GetName returns the executor name.
func GetName() string {
	return driverName
}

// PQ defines the CIP-002 migration executor.
type PQ struct {
	drivers.DriverBase
}

func newPQ() drivers.Driver {
	c := &PQ{}
	c.SetChild(c)
	c.SetExecutorType(types.LoadExecutorType(driverName))
	return c
}

// GetDriverName returns the executor driver name.
func (c *PQ) GetDriverName() string {
	return driverName
}

// CheckReceiptExecOk asks the framework to call ExecLocal only for successful receipts.
func (c *PQ) CheckReceiptExecOk() bool {
	return true
}

func (c *PQ) cfg() *types.Chain33Config {
	types.AssertConfig(c.GetAPI())
	return c.GetAPI().GetConfig()
}

// checkActive enforces the P1 activation and both driver enable heights.
func (c *PQ) checkActive() error {
	cfg := c.cfg()
	height := c.GetHeight()
	if !cfg.IsFork(height, types.ForkQuantumV1) {
		return types.ErrActionNotSupport
	}
	if _, err := address.LoadDriver(types.PQAddressID, height); err != nil {
		return err
	}
	if _, err := crypto.Load(leansphincs.Name, height); err != nil {
		return err
	}
	return nil
}

func validPQPublicKey(pub []byte) bool {
	return len(pub) == leansphincs.PubKeySize
}

func checkLegacyEnrollSender(tx *types.Transaction) error {
	sig := tx.GetSignature()
	if sig == nil {
		return types.ErrSign
	}
	if types.ExtractCryptoID(sig.Ty) == types.PQCryptoID || types.ExtractAddressID(sig.Ty) == types.PQAddressID {
		return pqty.ErrEnrollSenderType
	}
	return nil
}

func checkPQActionSender(tx *types.Transaction, kindError error) error {
	sig := tx.GetSignature()
	if sig == nil || types.ExtractCryptoID(sig.Ty) != types.PQCryptoID ||
		types.ExtractAddressID(sig.Ty) != types.PQAddressID {
		return kindError
	}
	return nil
}

func checkNextNonce(nonce uint64, state *pqty.PQEnrollment) error {
	if nonce <= state.GetNonce() {
		return pqty.ErrNonceTooLow
	}
	return nil
}

func loadEnrollment(db dbm.KV, oldAddr string) (*pqty.PQEnrollment, error) {
	value, err := db.Get(pqty.EnrollmentKey(oldAddr))
	if err != nil {
		if errors.Is(err, types.ErrNotFound) {
			return nil, pqty.ErrEnrollmentNotFound
		}
		return nil, err
	}
	if len(value) == 0 {
		return nil, pqty.ErrEnrollmentNotFound
	}
	var enrollment pqty.PQEnrollment
	if err := types.Decode(value, &enrollment); err != nil {
		return nil, err
	}
	return &enrollment, nil
}

// Exec_Enroll binds a PQ public key to the legacy address that signed the transaction.
func (c *PQ) Exec_Enroll(enroll *pqty.PQEnroll, tx *types.Transaction, _ int) (*types.Receipt, error) {
	if err := c.checkActive(); err != nil {
		return nil, err
	}
	cfg := c.cfg()
	height := c.GetHeight()
	if cfg.IsFork(height, types.ForkQuantumEnrollClose) || cfg.IsFork(height, types.ForkQuantumSunset) {
		return nil, pqty.ErrEnrollClosed
	}
	if err := checkLegacyEnrollSender(tx); err != nil {
		return nil, err
	}
	if enroll == nil || !validPQPublicKey(enroll.GetPqPubKey()) {
		return nil, pqty.ErrInvalidPQPublicKey
	}
	if enroll.GetAlgoID() != pqty.AlgoLeanSPHINCS {
		return nil, pqty.ErrInvalidAlgoID
	}
	if enroll.GetNonce() == 0 {
		return nil, pqty.ErrNonceTooLow
	}
	oldAddr := tx.From()
	key := pqty.EnrollmentKey(oldAddr)
	existing, err := c.GetStateDB().Get(key)
	if err != nil && !errors.Is(err, types.ErrNotFound) {
		return nil, err
	}
	if err == nil && len(existing) != 0 {
		return nil, pqty.ErrAlreadyEnrolled
	}
	state := &pqty.PQEnrollment{
		OldAddr:      oldAddr,
		PqPubKey:     append([]byte(nil), enroll.GetPqPubKey()...),
		AlgoID:       enroll.GetAlgoID(),
		Status:       pqty.EnrollmentStatusActive,
		EnrollHeight: height,
		Nonce:        enroll.GetNonce(),
	}
	value := types.Encode(state)
	if err := c.GetStateDB().Set(key, value); err != nil {
		return nil, err
	}
	return &types.Receipt{
		Ty:   types.ExecOk,
		KV:   []*types.KeyValue{{Key: key, Value: value}},
		Logs: []*types.ReceiptLog{{Ty: pqty.TyLogPQEnroll, Log: types.Encode(&pqty.ReceiptPQEnroll{Enrollment: state})}},
	}, nil
}

// Exec_Rotate replaces the enrolled PQ key. The transaction must be signed by
// the currently enrolled PQ key; the signed payload includes oldAddr, current
// pqPubKey, newPQPubKey, algoID and nonce. It stays available after the sunset
// because the old ECDSA key is not involved.
func (c *PQ) Exec_Rotate(rotate *pqty.PQRotate, tx *types.Transaction, _ int) (*types.Receipt, error) {
	if err := c.checkActive(); err != nil {
		return nil, err
	}
	if err := checkPQActionSender(tx, pqty.ErrRotateSenderType); err != nil {
		return nil, err
	}
	if rotate == nil || rotate.GetOldAddr() == "" {
		return nil, types.ErrInvalidParam
	}
	if !validPQPublicKey(rotate.GetNewPQPubKey()) {
		return nil, pqty.ErrInvalidPQPublicKey
	}
	if rotate.GetAlgoID() != pqty.AlgoLeanSPHINCS {
		return nil, pqty.ErrInvalidAlgoID
	}
	oldAddr := rotate.GetOldAddr()
	pre, err := loadEnrollment(c.GetStateDB(), oldAddr)
	if err != nil {
		return nil, err
	}
	sig := tx.GetSignature()
	if !bytes.Equal(pre.GetPqPubKey(), sig.GetPubkey()) ||
		!bytes.Equal(pre.GetPqPubKey(), rotate.GetPqPubKey()) {
		return nil, pqty.ErrRotateKeyMismatch
	}
	if err := checkNextNonce(rotate.GetNonce(), pre); err != nil {
		return nil, err
	}
	cur := &pqty.PQEnrollment{
		OldAddr:      pre.GetOldAddr(),
		PqPubKey:     append([]byte(nil), rotate.GetNewPQPubKey()...),
		AlgoID:       pre.GetAlgoID(),
		Status:       pqty.EnrollmentStatusActive,
		EnrollHeight: pre.GetEnrollHeight(),
		RotateHeight: c.GetHeight(),
		Nonce:        rotate.GetNonce(),
	}
	key := pqty.EnrollmentKey(oldAddr)
	value := types.Encode(cur)
	if err := c.GetStateDB().Set(key, value); err != nil {
		return nil, err
	}
	return &types.Receipt{
		Ty: types.ExecOk,
		KV: []*types.KeyValue{{Key: key, Value: value}},
		Logs: []*types.ReceiptLog{{
			Ty:  pqty.TyLogPQRotate,
			Log: types.Encode(&pqty.ReceiptPQRotate{Pre: pre, Cur: cur}),
		}},
	}, nil
}

// Exec_Migrate moves native coins from an enrolled old address to a pq-v2
// address. The transaction must be signed by the enrolled PQ key; its pq-v2
// address pays the transaction fee through the normal fee path.
func (c *PQ) Exec_Migrate(migrate *pqty.PQMigrate, tx *types.Transaction, _ int) (*types.Receipt, error) {
	if err := c.checkActive(); err != nil {
		return nil, err
	}
	if err := checkPQActionSender(tx, pqty.ErrMigrateSenderType); err != nil {
		return nil, err
	}
	if migrate == nil || migrate.GetOldAddr() == "" {
		return nil, types.ErrInvalidParam
	}
	oldAddr := migrate.GetOldAddr()
	state, err := loadEnrollment(c.GetStateDB(), oldAddr)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(state.GetPqPubKey(), tx.GetSignature().GetPubkey()) {
		return nil, pqty.ErrMigrateKeyMismatch
	}
	if err := checkNextNonce(migrate.GetNonce(), state); err != nil {
		return nil, err
	}
	to := migrate.GetTo()
	if to == "" {
		to = tx.From()
	}
	driver, err := address.LoadDriver(types.PQAddressID, c.GetHeight())
	if err != nil {
		return nil, err
	}
	if err := driver.ValidateAddr(to); err != nil {
		return nil, pqty.ErrInvalidMigrateDestination
	}
	if migrate.GetAmount() <= 0 {
		return nil, types.ErrAmount
	}
	receipt, err := c.GetCoinsAccount().Transfer(oldAddr, to, migrate.GetAmount())
	if err != nil {
		return nil, err
	}
	next := &pqty.PQEnrollment{
		OldAddr:      state.GetOldAddr(),
		PqPubKey:     append([]byte(nil), state.GetPqPubKey()...),
		AlgoID:       state.GetAlgoID(),
		Status:       state.GetStatus(),
		EnrollHeight: state.GetEnrollHeight(),
		RotateHeight: state.GetRotateHeight(),
		Nonce:        migrate.GetNonce(),
	}
	key := pqty.EnrollmentKey(oldAddr)
	value := types.Encode(next)
	if err := c.GetStateDB().Set(key, value); err != nil {
		return nil, err
	}
	receipt.KV = append(receipt.KV, &types.KeyValue{Key: key, Value: value})
	receipt.Logs = append(receipt.Logs, &types.ReceiptLog{
		Ty: pqty.TyLogPQMigrate,
		Log: types.Encode(&pqty.ReceiptPQMigrate{
			OldAddr: oldAddr,
			To:      to,
			Amount:  migrate.GetAmount(),
			Nonce:   migrate.GetNonce(),
		}),
	})
	return receipt, nil
}
