// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package executor

import (
	"errors"
	"testing"

	"github.com/33cn/chain33/client"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	dbm "github.com/33cn/chain33/common/db"
	"github.com/33cn/chain33/queue"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	drivers "github.com/33cn/chain33/system/dapp"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/stretchr/testify/require"
)

var pqTestCfg = newPQTestConfig()

func newPQTestConfig() *types.Chain33Config {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	cfg.SetFork(types.ForkQuantumV1, 0)
	cfg.SetFork(types.ForkQuantumEnrollClose, 1000)
	cfg.SetFork(types.ForkQuantumSunset, 2000)
	return cfg
}

func init() {
	// Enable every default crypto driver plus leanSPHINCS at height 0 for these tests.
	names, _ := crypto.GetCryptoList()
	enable := make([]string, 0, len(names))
	for _, name := range names {
		if name != "none" {
			enable = append(enable, name)
		}
	}
	crypto.Init(&crypto.Config{EnableTypes: enable, EnableHeight: map[string]int64{"leansphincs": 0}}, nil)
	address.Init(&address.Config{EnableHeight: map[string]int64{"pq": 0}})
	Init(driverName, pqTestCfg, nil)
}

func newPQTestEnv(t *testing.T) (*PQ, *types.Chain33Config) {
	t.Helper()
	cfg := newPQTestConfig()
	q := queue.New("pq-executor-" + t.Name())
	q.SetConfig(cfg)
	api, err := client.New(q.Client(), nil)
	require.NoError(t, err)
	dir, stateDB, kvDB := util.CreateTestDB()
	c := newPQ().(*PQ)
	c.SetAPI(api)
	c.SetStateDB(stateDB)
	c.SetLocalDB(kvDB)
	c.SetEnv(0, 123, 1)
	t.Cleanup(func() {
		util.CloseTestDB(dir, stateDB)
		q.Close()
	})
	return c, cfg
}

func newPQTestKey(t *testing.T, seed byte) crypto.PrivKey {
	t.Helper()
	buf := make([]byte, leansphincs.SeedSize)
	for i := range buf {
		buf[i] = seed + byte(i*11)
	}
	key, err := leansphincs.Driver{}.PrivKeyFromBytes(buf)
	require.NoError(t, err)
	return key
}

func newLegacyTestKey(t *testing.T) (string, crypto.PrivKey) {
	t.Helper()
	cr, err := crypto.Load(types.GetSignName("", types.SECP256K1), -1)
	require.NoError(t, err)
	priv, err := cr.GenKey()
	require.NoError(t, err)
	return address.PubKeyToAddr(address.DefaultID, priv.PubKey().Bytes()), priv
}

func newPQActionTx(t *testing.T, cfg *types.Chain33Config, action *pqty.PQAction) *types.Transaction {
	t.Helper()
	return &types.Transaction{
		Execer:  []byte(pqty.PQX),
		Payload: types.Encode(action),
		To:      drivers.ExecAddress(pqty.PQX),
		ChainID: cfg.GetChainID(),
	}
}

func enrollAction(pub []byte, algo uint32, nonce uint64) *pqty.PQAction {
	return &pqty.PQAction{
		Ty: pqty.PQActionEnroll,
		Value: &pqty.PQAction_Enroll{Enroll: &pqty.PQEnroll{
			PqPubKey: pub, AlgoID: algo, Nonce: nonce,
		}},
	}
}

func rotateAction(oldAddr string, currentPub, newPub []byte, algo uint32, nonce uint64) *pqty.PQAction {
	return &pqty.PQAction{
		Ty: pqty.PQActionRotate,
		Value: &pqty.PQAction_Rotate{Rotate: &pqty.PQRotate{
			OldAddr: oldAddr, PqPubKey: currentPub, NewPQPubKey: newPub,
			AlgoID: algo, Nonce: nonce,
		}},
	}
}

func migrateAction(oldAddr, to string, amount int64, nonce uint64) *pqty.PQAction {
	return &pqty.PQAction{
		Ty: pqty.PQActionMigrate,
		Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
			OldAddr: oldAddr, To: to, Amount: amount, Nonce: nonce,
		}},
	}
}

func signLegacyAction(t *testing.T, tx *types.Transaction, priv crypto.PrivKey) {
	t.Helper()
	ty := types.EncodeSignID(types.SECP256K1, address.DefaultID)
	require.NoError(t, tx.SignTx(ty, priv))
}

func signPQAction(t *testing.T, tx *types.Transaction, priv crypto.PrivKey) {
	t.Helper()
	ty := types.EncodeSignID(types.PQCryptoID, types.PQAddressID)
	require.NoError(t, tx.SignTx(ty, priv))
}

func execAction(t *testing.T, c *PQ, cfg *types.Chain33Config, action *pqty.PQAction, sign func(*types.Transaction)) (*types.Receipt, error) {
	t.Helper()
	tx := newPQActionTx(t, cfg, action)
	if sign != nil {
		sign(tx)
	}
	return c.Exec(tx, 0)
}

func TestPQEnrollRotateMigrate(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	oldAddr, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 1)
	newPQPriv := newPQTestKey(t, 70)
	pqAddr := address.PubKeyToAddr(types.PQAddressID, pqPriv.PubKey().Bytes())

	enroll := enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1)
	receipt, err := execAction(t, c, cfg, enroll, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.Len(t, receipt.Logs, 1)
	require.Equal(t, pqty.TyLogPQEnroll, receipt.GetLogs()[0].GetTy())

	state, err := c.Query_GetEnrollment(&types.ReqString{Data: oldAddr})
	require.NoError(t, err)
	stored := state.(*pqty.PQEnrollment)
	require.Equal(t, oldAddr, stored.GetOldAddr())
	require.Equal(t, pqPriv.PubKey().Bytes(), stored.GetPqPubKey())
	require.Equal(t, pqty.EnrollmentStatusActive, stored.GetStatus())
	require.Equal(t, int64(0), stored.GetEnrollHeight())
	require.Equal(t, uint64(1), stored.GetNonce())

	// Duplicate enroll cannot overwrite the registered key (first wins).
	dup := enrollAction(newPQPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 2)
	_, err = execAction(t, c, cfg, dup, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrAlreadyEnrolled)

	// Rotate is signed by the currently enrolled PQ key, not by the old address.
	newPub := newPQPriv.PubKey().Bytes()
	oldPub := pqPriv.PubKey().Bytes()
	rotate := rotateAction(oldAddr, oldPub, newPub, pqty.AlgoLeanSPHINCS, 2)
	receipt, err = execAction(t, c, cfg, rotate, func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.NoError(t, err)
	require.Len(t, receipt.Logs, 1)
	require.Equal(t, pqty.TyLogPQRotate, receipt.GetLogs()[0].GetTy())
	state, err = c.Query_GetEnrollment(&types.ReqString{Data: oldAddr})
	require.NoError(t, err)
	require.Equal(t, newPub, state.(*pqty.PQEnrollment).GetPqPubKey())
	require.Equal(t, uint64(2), state.(*pqty.PQEnrollment).GetNonce())

	const startBalance = int64(100000000)
	_, err = c.GetCoinsAccount().GenesisInit(oldAddr, startBalance)
	require.NoError(t, err)

	// A rotated-out key cannot migrate.
	migrate := migrateAction(oldAddr, pqAddr, 12345, 3)
	_, err = execAction(t, c, cfg, migrate, func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, pqty.ErrMigrateKeyMismatch)

	// The new key migrates and advances the persisted nonce.
	migrate = migrateAction(oldAddr, pqAddr, 12345, 3)
	receipt, err = execAction(t, c, cfg, migrate, func(tx *types.Transaction) { signPQAction(t, tx, newPQPriv) })
	require.NoError(t, err)
	require.Equal(t, startBalance-12345, c.GetCoinsAccount().LoadAccount(oldAddr).GetBalance())
	require.Equal(t, int64(12345), c.GetCoinsAccount().LoadAccount(pqAddr).GetBalance())
	state, err = c.Query_GetEnrollment(&types.ReqString{Data: oldAddr})
	require.NoError(t, err)
	require.Equal(t, uint64(3), state.(*pqty.PQEnrollment).GetNonce())
	var foundMigrateLog bool
	for _, logItem := range receipt.GetLogs() {
		if logItem.GetTy() == pqty.TyLogPQMigrate {
			foundMigrateLog = true
		}
	}
	require.True(t, foundMigrateLog, "migrate receipt must carry the pq migrate log")

	// Reusing a nonce is rejected even for a different payload.
	replay := migrateAction(oldAddr, pqAddr, 1, 3)
	_, err = execAction(t, c, cfg, replay, func(tx *types.Transaction) { signPQAction(t, tx, newPQPriv) })
	require.ErrorIs(t, err, pqty.ErrNonceTooLow)
}

func TestPQEnrollValidation(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	_, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 2)

	badKey := enrollAction(make([]byte, leansphincs.PubKeySize-1), pqty.AlgoLeanSPHINCS, 1)
	_, err := execAction(t, c, cfg, badKey, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrInvalidPQPublicKey)

	badAlgo := enrollAction(pqPriv.PubKey().Bytes(), 2, 1)
	_, err = execAction(t, c, cfg, badAlgo, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrInvalidAlgoID)

	zeroNonce := enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 0)
	_, err = execAction(t, c, cfg, zeroNonce, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrNonceTooLow)

	// A pq-v2 signer cannot enroll: Enroll is only for legacy addresses.
	pqSigned := enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1)
	_, err = execAction(t, c, cfg, pqSigned, func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, pqty.ErrEnrollSenderType)
}

func TestPQEnrollClosed(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	_, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 3)
	enroll := enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1)

	// Closing the enrollment window before sunset rejects new Enroll actions.
	cfg.SetFork(types.ForkQuantumEnrollClose, 5)
	c.SetEnv(5, 123, 1)
	_, err := execAction(t, c, cfg, enroll, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrEnrollClosed)

	// Sunset also closes Enroll even when the close fork is left off.
	cfg.SetFork(types.ForkQuantumEnrollClose, types.MaxHeight)
	cfg.SetFork(types.ForkQuantumSunset, 5)
	_, err = execAction(t, c, cfg, enroll, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrEnrollClosed)
}

// ForkQuantumV1 未到高度时，pq 执行器的所有动作都必须被拒绝。
func TestPQRejectedBeforeQuantumV1(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	_, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 4)
	enroll := enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1)

	cfg.SetFork(types.ForkQuantumV1, 5)
	c.SetEnv(1, 123, 1)
	_, err := execAction(t, c, cfg, enroll, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, types.ErrActionNotSupport)

	cfg.SetFork(types.ForkQuantumV1, types.MaxHeight)
	_, err = execAction(t, c, cfg, enroll, func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, types.ErrActionNotSupport)
}

func TestPQMigrateValidation(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	oldAddr, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 4)
	otherPQPriv := newPQTestKey(t, 80)
	_, err := execAction(t, c, cfg,
		enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1),
		func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.NoError(t, err)
	_, err = c.GetCoinsAccount().GenesisInit(oldAddr, 100000000)
	require.NoError(t, err)

	dest := address.PubKeyToAddr(types.PQAddressID, pqPriv.PubKey().Bytes())

	// A different PQ key cannot migrate an enrollment it does not own.
	_, err = execAction(t, c, cfg, migrateAction(oldAddr, dest, 10, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, otherPQPriv) })
	require.ErrorIs(t, err, pqty.ErrMigrateKeyMismatch)

	// Destination must be a valid pq-v2 address and amount must be positive.
	_, err = execAction(t, c, cfg, migrateAction(oldAddr, oldAddr, 10, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, pqty.ErrInvalidMigrateDestination)
	_, err = execAction(t, c, cfg, migrateAction(oldAddr, dest, 0, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, types.ErrAmount)

	// Unknown old address has no enrollment.
	unknown := migrateAction("not-enrolled", dest, 10, 2)
	_, err = execAction(t, c, cfg, unknown, func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, pqty.ErrEnrollmentNotFound)
}

func TestPQRotateByEnrolledKey(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	oldAddr, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 5)
	newPQPriv := newPQTestKey(t, 90)
	_, err := execAction(t, c, cfg,
		enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1),
		func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.NoError(t, err)

	oldPub := pqPriv.PubKey().Bytes()
	newPub := newPQPriv.PubKey().Bytes()

	// The old ECDSA address cannot initiate Rotate anymore.
	_, err = execAction(t, c, cfg, rotateAction(oldAddr, oldPub, newPub, pqty.AlgoLeanSPHINCS, 2),
		func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, pqty.ErrRotateSenderType)

	// A different PQ key cannot rotate the enrollment.
	_, err = execAction(t, c, cfg, rotateAction(oldAddr, oldPub, newPub, pqty.AlgoLeanSPHINCS, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, newPQPriv) })
	require.ErrorIs(t, err, pqty.ErrRotateKeyMismatch)

	// The signed payload must carry the currently enrolled public key.
	_, err = execAction(t, c, cfg, rotateAction(oldAddr, newPub, newPub, pqty.AlgoLeanSPHINCS, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, pqty.ErrRotateKeyMismatch)

	// Nonce must advance.
	_, err = execAction(t, c, cfg, rotateAction(oldAddr, oldPub, newPub, pqty.AlgoLeanSPHINCS, 1),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, pqty.ErrNonceTooLow)

	// Correct rotation.
	_, err = execAction(t, c, cfg, rotateAction(oldAddr, oldPub, newPub, pqty.AlgoLeanSPHINCS, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.NoError(t, err)
	state, err := c.Query_GetEnrollment(&types.ReqString{Data: oldAddr})
	require.NoError(t, err)
	require.Equal(t, newPub, state.(*pqty.PQEnrollment).GetPqPubKey())

	// Rotation remains available after the sunset fork because it only needs
	// the current PQ key, not the legacy address signature.
	cfg.SetFork(types.ForkQuantumSunset, 5)
	c.SetEnv(5, 123, 1)
	thirdPQPriv := newPQTestKey(t, 130)
	_, err = execAction(t, c, cfg,
		rotateAction(oldAddr, newPub, thirdPQPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 3),
		func(tx *types.Transaction) { signPQAction(t, tx, newPQPriv) })
	require.NoError(t, err)
	state, err = c.Query_GetEnrollment(&types.ReqString{Data: oldAddr})
	require.NoError(t, err)
	require.Equal(t, thirdPQPriv.PubKey().Bytes(), state.(*pqty.PQEnrollment).GetPqPubKey())
}

func TestEnrollmentKeyNormalizesEthAddressCase(t *testing.T) {
	lower := "0x52908400098527886e0f7030069857d2e4169ee7"
	checksummed := ethcommon.HexToAddress(lower).Hex()
	require.NotEqual(t, lower, checksummed)
	require.Equal(t, pqty.EnrollmentKey(lower), pqty.EnrollmentKey(checksummed),
		"the same eth address must address the same enrollment record")
}

type failingGetKV struct {
	dbm.KV
	key string
	err error
}

func (db failingGetKV) Get(key []byte) ([]byte, error) {
	if string(key) == db.key {
		return nil, db.err
	}
	return db.KV.Get(key)
}

func TestPQEnrollFailsClosedOnDBError(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	oldAddr, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 110)
	key := pqty.EnrollmentKey(oldAddr)
	base := c.GetStateDB()
	dbErr := errors.New("state db unavailable")
	c.SetStateDB(failingGetKV{KV: base, key: string(key), err: dbErr})

	_, err := execAction(t, c, cfg,
		enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1),
		func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.ErrorIs(t, err, dbErr)
	require.NotErrorIs(t, err, pqty.ErrAlreadyEnrolled)
	value, err := base.Get(key)
	require.ErrorIs(t, err, types.ErrNotFound)
	require.Empty(t, value)
}

func TestPQLoadEnrollmentFailsClosedOnDBError(t *testing.T) {
	c, cfg := newPQTestEnv(t)
	oldAddr, oldPriv := newLegacyTestKey(t)
	pqPriv := newPQTestKey(t, 111)
	newPQPriv := newPQTestKey(t, 120)
	enroll := enrollAction(pqPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 1)
	_, err := execAction(t, c, cfg, enroll,
		func(tx *types.Transaction) { signLegacyAction(t, tx, oldPriv) })
	require.NoError(t, err)

	base := c.GetStateDB()
	key := pqty.EnrollmentKey(oldAddr)
	dbErr := errors.New("state db unavailable")
	c.SetStateDB(failingGetKV{KV: base, key: string(key), err: dbErr})

	_, err = execAction(t, c, cfg,
		rotateAction(oldAddr, pqPriv.PubKey().Bytes(), newPQPriv.PubKey().Bytes(), pqty.AlgoLeanSPHINCS, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, dbErr)
	require.NotErrorIs(t, err, pqty.ErrEnrollmentNotFound)

	_, err = execAction(t, c, cfg, migrateAction(oldAddr, oldAddr, 1, 2),
		func(tx *types.Transaction) { signPQAction(t, tx, pqPriv) })
	require.ErrorIs(t, err, dbErr)
	require.NotErrorIs(t, err, pqty.ErrEnrollmentNotFound)
}
