//go:build integration

package executor_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	"github.com/33cn/chain33/util/testnode"
	"github.com/stretchr/testify/require"
)

const pqDefaultGenesis = `genesis = "14KEKbYtKKQm4wMthSK9J4La4nAiidGozt"`

func newPQIntegrationConfig(t *testing.T, sunset int64, genesis string) *types.Chain33Config {
	raw := types.MergeCfg(types.GetDefaultCfgstring(),
		types.ReadFile("../cmd/chain33/chain33.fork.toml"))
	raw = strings.Replace(raw, "ForkQuantumV1 = -1", "ForkQuantumV1 = 0", 1)
	if sunset >= 0 {
		raw = strings.Replace(raw, "ForkQuantumSunset = -1",
			fmt.Sprintf("ForkQuantumSunset = %d", sunset), 1)
	}
	if genesis != "" {
		raw = strings.ReplaceAll(raw, pqDefaultGenesis, `genesis = "`+genesis+`"`)
	}
	// Exercise the independent CIP-002 coins permission gate.
	raw = strings.Replace(raw, "ForkFriendExecer = 0", "ForkFriendExecer = -1", 1)
	cfg := types.NewChain33Config(raw)
	require.Equal(t, int64(0), cfg.GetFork(types.ForkQuantumV1))
	require.False(t, cfg.IsDappFork(1, "coins", "ForkFriendExecer"))
	return cfg
}

func newIntegrationPQKey(t *testing.T, seed byte) crypto.PrivKey {
	t.Helper()
	buf := make([]byte, leansphincs.SeedSize)
	for i := range buf {
		buf[i] = seed + byte(i*11)
	}
	key, err := leansphincs.Driver{}.PrivKeyFromBytes(buf)
	require.NoError(t, err)
	return key
}

func newPQActionTx(t *testing.T, cfg *types.Chain33Config, action *pqty.PQAction, signID int32, priv crypto.PrivKey) *types.Transaction {
	t.Helper()
	tx := &types.Transaction{Payload: types.Encode(action), Fee: 2_000_000}
	tx, err := types.FormatTx(cfg, pqty.PQX, tx)
	require.NoError(t, err)
	require.NoError(t, tx.SignTx(signID, priv))
	return tx
}

func sendIntegrationTx(t *testing.T, mocker *testnode.Chain33Mock, tx *types.Transaction) *types.TransactionDetail {
	t.Helper()
	reply, err := mocker.GetAPI().SendTx(tx)
	require.NoError(t, err)
	require.True(t, reply.GetIsOk(), string(reply.GetMsg()))
	hash := reply.GetMsg()
	deadline := time.Now().Add(20 * time.Second)
	for {
		detail, queryErr := mocker.GetAPI().QueryTx(&types.ReqHash{Hash: hash})
		if queryErr == nil {
			require.Equal(t, int32(types.ExecOk), detail.GetReceipt().GetTy(), detail.String())
			return detail
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for tx %x: %v", hash, queryErr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func integrationBalance(t *testing.T, mocker *testnode.Chain33Mock, addr string) int64 {
	t.Helper()
	header, err := mocker.GetAPI().GetLastHeader()
	require.NoError(t, err)
	return mocker.GetAccount(header.GetStateHash(), addr).GetBalance()
}

func queryEnrollment(t *testing.T, api interface {
	Query(string, string, types.Message) (types.Message, error)
}, addr string) *pqty.PQEnrollment {
	t.Helper()
	msg, err := api.Query(pqty.PQX, "GetEnrollment", &types.ReqString{Data: addr})
	require.NoError(t, err)
	state, ok := msg.(*pqty.PQEnrollment)
	require.True(t, ok, "unexpected enrollment query reply %T", msg)
	return state
}

func TestPQExecutorEndToEnd(t *testing.T) {
	cfg := newPQIntegrationConfig(t, -1, "")
	mocker := testnode.NewWithConfig(cfg, nil)
	require.NotNil(t, mocker)
	defer mocker.Close()
	mocker.Listen()
	require.NoError(t, mocker.SendHot())

	oldAddr := mocker.GetHotAddress()
	oldPriv := mocker.GetHotKey()
	pqPriv1 := newIntegrationPQKey(t, 11)
	pqPriv2 := newIntegrationPQKey(t, 29)
	pqAddr1 := address.PubKeyToAddr(types.PQAddressID, pqPriv1.PubKey().Bytes())
	pqAddr2 := address.PubKeyToAddr(types.PQAddressID, pqPriv2.PubKey().Bytes())

	// Fund both PQ addresses so Rotate and Migrate can pay their own fees.
	sendIntegrationTx(t, mocker, util.CreateCoinsTx(cfg, oldPriv, pqAddr1, 1000*types.DefaultCoinPrecision))
	sendIntegrationTx(t, mocker, util.CreateCoinsTx(cfg, oldPriv, pqAddr2, 1000*types.DefaultCoinPrecision))

	legacySignID := types.EncodeSignID(types.SECP256K1, address.DefaultID)
	pqSignID := types.EncodeSignID(types.PQCryptoID, types.PQAddressID)

	enroll := &pqty.PQAction{
		Ty: pqty.PQActionEnroll,
		Value: &pqty.PQAction_Enroll{Enroll: &pqty.PQEnroll{
			PqPubKey: pqPriv1.PubKey().Bytes(), AlgoID: pqty.AlgoLeanSPHINCS, Nonce: 1,
		}},
	}
	sendIntegrationTx(t, mocker, newPQActionTx(t, cfg, enroll, legacySignID, oldPriv))
	state := queryEnrollment(t, mocker.GetAPI(), oldAddr)
	require.Equal(t, uint64(1), state.GetNonce())
	require.Equal(t, pqPriv1.PubKey().Bytes(), state.GetPqPubKey())

	rotate := &pqty.PQAction{
		Ty: pqty.PQActionRotate,
		Value: &pqty.PQAction_Rotate{Rotate: &pqty.PQRotate{
			OldAddr: oldAddr, PqPubKey: pqPriv1.PubKey().Bytes(),
			NewPQPubKey: pqPriv2.PubKey().Bytes(), AlgoID: pqty.AlgoLeanSPHINCS, Nonce: 2,
		}},
	}
	sendIntegrationTx(t, mocker, newPQActionTx(t, cfg, rotate, pqSignID, pqPriv1))
	state = queryEnrollment(t, mocker.GetAPI(), oldAddr)
	require.Equal(t, uint64(2), state.GetNonce())
	require.Equal(t, pqPriv2.PubKey().Bytes(), state.GetPqPubKey())

	amount := int64(10) * types.DefaultCoinPrecision
	oldBefore := integrationBalance(t, mocker, oldAddr)
	destBefore := integrationBalance(t, mocker, pqAddr2)
	migrate := &pqty.PQAction{
		Ty: pqty.PQActionMigrate,
		Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
			OldAddr: oldAddr, Amount: amount, Nonce: 3,
		}},
	}
	detail := sendIntegrationTx(t, mocker, newPQActionTx(t, cfg, migrate, pqSignID, pqPriv2))
	state = queryEnrollment(t, mocker.GetAPI(), oldAddr)
	require.Equal(t, uint64(3), state.GetNonce())
	require.Equal(t, oldBefore-amount, integrationBalance(t, mocker, oldAddr))
	require.Equal(t, destBefore+amount-detail.GetTx().GetFee(),
		integrationBalance(t, mocker, pqAddr2))
}

func TestPQSunsetEnforcementEndToEnd(t *testing.T) {
	pqPriv := newIntegrationPQKey(t, 41)
	pqAddr := address.PubKeyToAddr(types.PQAddressID, pqPriv.PubKey().Bytes())
	cfg := newPQIntegrationConfig(t, 1, pqAddr)
	mocker := testnode.NewWithConfig(cfg, nil)
	require.NotNil(t, mocker)
	defer mocker.Close()
	mocker.Listen()

	destAddr, _ := util.Genaddress()
	coinsExec := types.LoadExecutorType(cfg.GetCoinExec())
	require.NotNil(t, coinsExec)
	coinsTx, err := coinsExec.AssertCreate(&types.CreateTx{
		To: destAddr, Amount: types.DefaultCoinPrecision,
	})
	require.NoError(t, err)
	coinsTx.To = destAddr
	coinsTx.Fee = 1_000_000
	coinsTx, err = types.FormatTx(cfg, cfg.GetCoinExec(), coinsTx)
	require.NoError(t, err)
	require.NoError(t, coinsTx.SignTx(types.EncodeSignID(types.PQCryptoID, types.PQAddressID), pqPriv))
	sendIntegrationTx(t, mocker, coinsTx)
	require.Equal(t, types.DefaultCoinPrecision, integrationBalance(t, mocker, destAddr))

	legacyAddr, legacyPriv := util.Genaddress()
	legacyTx := util.CreateCoinsTx(cfg, legacyPriv, destAddr, types.DefaultCoinPrecision)
	_, err = mocker.GetAPI().SendTx(legacyTx)
	require.Error(t, err)
	require.ErrorContains(t, err, types.ErrQuantumSunset.Error(),
		"Sunset must reject a legacy-signed transaction from %s", legacyAddr)
}
