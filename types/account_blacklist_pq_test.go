// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types_test

import (
	"testing"

	"github.com/33cn/chain33/common/address"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

const (
	pqBlockedBtcAddr = "14KEKbYtKKQm4wMthSK9J4La4nAiidGozt"
	pqBlockedEthAddr = "0x742d35Cc6634C0532925a3b844Bc9e7595f0bEb0"
	pqNormalBtcAddr  = "1JmFaA6unrCFYEWPGRi7uuXY1KthTJxJEP"
)

func newPQBlocklistTestTx(t *testing.T, action *pqty.PQAction) *types.Transaction {
	t.Helper()
	tx := &types.Transaction{
		Execer:  []byte("pq"),
		To:      address.ExecAddress("pq"),
		Payload: types.Encode(action),
		Signature: &types.Signature{
			Ty:     types.EncodeSignID(types.SECP256K1, address.DefaultID),
			Pubkey: make([]byte, 33),
		},
	}
	require.NotEqual(t, pqBlockedBtcAddr, tx.From())
	require.NotEqual(t, pqBlockedEthAddr, tx.From())
	return tx
}

func TestCheckTxBlockedAccountPQPayload(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	restore := cfg.SetBlockedAccountsForTest(0, []string{pqBlockedBtcAddr, pqBlockedEthAddr})
	t.Cleanup(restore)

	normalMigrate := &pqty.PQAction{
		Ty: pqty.PQActionMigrate,
		Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
			OldAddr: pqNormalBtcAddr,
			To:      pqNormalBtcAddr,
			Amount:  1,
			Nonce:   1,
		}},
	}
	require.NoError(t, types.CheckTxBlockedAccount(cfg, 0, newPQBlocklistTestTx(t, normalMigrate)))

	normalRotate := &pqty.PQAction{
		Ty: pqty.PQActionRotate,
		Value: &pqty.PQAction_Rotate{Rotate: &pqty.PQRotate{
			OldAddr: pqNormalBtcAddr,
			Nonce:   1,
		}},
	}
	require.NoError(t, types.CheckTxBlockedAccount(cfg, 0, newPQBlocklistTestTx(t, normalRotate)))

	cases := []struct {
		name   string
		action *pqty.PQAction
	}{
		{
			name: "migrate blocked oldAddr",
			action: &pqty.PQAction{
				Ty: pqty.PQActionMigrate,
				Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
					OldAddr: pqBlockedBtcAddr,
					To:      pqNormalBtcAddr,
					Amount:  1,
					Nonce:   1,
				}},
			},
		},
		{
			name: "migrate blocked destination",
			action: &pqty.PQAction{
				Ty: pqty.PQActionMigrate,
				Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
					OldAddr: pqNormalBtcAddr,
					To:      pqBlockedEthAddr,
					Amount:  1,
					Nonce:   1,
				}},
			},
		},
		{
			name: "rotate blocked oldAddr",
			action: &pqty.PQAction{
				Ty: pqty.PQActionRotate,
				Value: &pqty.PQAction_Rotate{Rotate: &pqty.PQRotate{
					OldAddr: pqBlockedBtcAddr,
					Nonce:   1,
				}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := newPQBlocklistTestTx(t, tc.action)
			err := types.CheckTxBlockedAccount(cfg, 0, tx)
			require.ErrorIs(t, err, types.ErrBlockedAccount)
			err = types.CheckTxBlockedAccountImmediate(cfg, 0, tx)
			require.ErrorIs(t, err, types.ErrBlockedAccount)
		})
	}

	t.Run("malformed payload is left to action decoding", func(t *testing.T) {
		tx := newPQBlocklistTestTx(t, normalMigrate)
		tx.Payload = []byte{0xff}
		require.NoError(t, types.CheckTxBlockedAccount(cfg, 0, tx))
	})
}
