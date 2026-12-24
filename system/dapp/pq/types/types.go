// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package types defines the CIP-002 pq system executor action and state types.
package types

import (
	"errors"
	"reflect"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/types"
)

const (
	// PQX is the system executor name of the CIP-002 migration executor.
	PQX = "pq"
	// PQActionEnroll registers a PQ public key for an old address.
	PQActionEnroll int32 = 1
	// PQActionMigrate moves native coins from an enrolled old address to a pq-v2 address.
	PQActionMigrate int32 = 2
	// PQActionRotate replaces the PQ public key enrolled for an old address.
	PQActionRotate int32 = 3

	// AlgoLeanSPHINCS is the only algorithm ID CIP-002 allows in an enrollment.
	AlgoLeanSPHINCS uint32 = 1
	// EnrollmentStatusActive is the only persisted enrollment status.
	EnrollmentStatusActive int32 = 1

	// TyLogPQEnroll is emitted when an old address enrolls a PQ key.
	TyLogPQEnroll int32 = 101
	// TyLogPQRotate is emitted when the enrolled PQ key is rotated.
	TyLogPQRotate int32 = 102
	// TyLogPQMigrate is emitted when native coins are migrated from an old address.
	TyLogPQMigrate int32 = 103
)

var (
	// ErrEnrollmentNotFound is returned when an old address is not enrolled.
	ErrEnrollmentNotFound = errors.New("pq: enrollment not found")
	// ErrAlreadyEnrolled is returned when Enroll is called for an already enrolled address.
	ErrAlreadyEnrolled = errors.New("pq: address already enrolled")
	// ErrEnrollClosed is returned when Enroll is attempted at or after the sunset fork.
	ErrEnrollClosed = errors.New("pq: enrollment closed at sunset")
	// ErrRotateSenderType is returned when Rotate is not signed by a pq-v2 address.
	ErrRotateSenderType = errors.New("pq: rotate must be signed by a pq-v2 address")
	// ErrRotateKeyMismatch is returned when Rotate does not present the currently enrolled PQ key.
	ErrRotateKeyMismatch = errors.New("pq: rotate signer is not the enrolled pq key")
	// ErrNonceTooLow is returned when an action nonce is not greater than the stored nonce.
	ErrNonceTooLow = errors.New("pq: action nonce must be greater than the stored nonce")
	// ErrEnrollSenderType is returned when Enroll is not signed by a legacy address.
	ErrEnrollSenderType = errors.New("pq: enroll must be signed by a legacy address")
	// ErrMigrateSenderType is returned when Migrate is not signed by a pq-v2 address.
	ErrMigrateSenderType = errors.New("pq: migrate must be signed by a pq-v2 address")
	// ErrMigrateKeyMismatch is returned when the signer key is not the enrolled PQ key.
	ErrMigrateKeyMismatch = errors.New("pq: signer is not the enrolled pq key")
	// ErrInvalidPQPublicKey is returned for a malformed leanSPHINCS public key.
	ErrInvalidPQPublicKey = errors.New("pq: invalid pq public key")
	// ErrInvalidAlgoID is returned for an algorithm other than leanSPHINCS-layered.
	ErrInvalidAlgoID = errors.New("pq: unsupported pq algorithm id")
	// ErrInvalidMigrateDestination is returned when Migrate's recipient is not a pq-v2 address.
	ErrInvalidMigrateDestination = errors.New("pq: migrate destination must be a pq-v2 address")
)

var actionName = map[string]int32{
	"Enroll":  PQActionEnroll,
	"Migrate": PQActionMigrate,
	"Rotate":  PQActionRotate,
}

var logmap = map[int64]*types.LogInfo{
	int64(TyLogPQEnroll):  {Ty: reflect.TypeOf(ReceiptPQEnroll{}), Name: "LogPQEnroll"},
	int64(TyLogPQRotate):  {Ty: reflect.TypeOf(ReceiptPQRotate{}), Name: "LogPQRotate"},
	int64(TyLogPQMigrate): {Ty: reflect.TypeOf(ReceiptPQMigrate{}), Name: "LogPQMigrate"},
}

// EnrollmentKey is the state key of an old address's enrollment record.
func EnrollmentKey(oldAddr string) []byte {
	key := make([]byte, 0, len("mavl-pq-enroll-")+len(oldAddr))
	key = append(key, "mavl-pq-enroll-"...)
	key = append(key, address.FormatAddrKey(oldAddr)...)
	return key
}

func init() {
	types.AllowUserExec = append(types.AllowUserExec, []byte(PQX))
	types.RegFork(PQX, InitFork)
	types.RegExec(PQX, InitExecutor)
}

// InitFork registers the pq fork used by config validation and AllowUserExec.
// The executor itself is activated by ForkQuantumV1. The [fork.sub.pq] section
// must exist so pq stays in AllowUserExec; its Enable value is synchronized to
// ForkQuantumV1 during config initialization (stage-A driver enable heights do
// not move the executor activation earlier).
func InitFork(cfg *types.Chain33Config) {
	cfg.RegisterDappFork(PQX, "Enable", types.MaxHeight)
}

// InitExecutor registers the pq executor type.
func InitExecutor(cfg *types.Chain33Config) {
	types.RegistorExecutor(PQX, NewType(cfg))
}

// PQType implements types.ExecutorType for the pq system executor.
type PQType struct {
	types.ExecTypeBase
}

// NewType creates the pq executor type.
func NewType(cfg *types.Chain33Config) *PQType {
	c := &PQType{}
	c.SetChild(c)
	c.SetConfig(cfg)
	return c
}

// GetPayload returns the pq action wrapper.
func (c *PQType) GetPayload() types.Message {
	return &PQAction{}
}

// GetName returns the executor name.
func (c *PQType) GetName() string {
	return PQX
}

// GetLogMap returns the receipt log mapping.
func (c *PQType) GetLogMap() map[int64]*types.LogInfo {
	return logmap
}

// GetTypeMap returns the action name to action type mapping.
func (c *PQType) GetTypeMap() map[string]int32 {
	return actionName
}
