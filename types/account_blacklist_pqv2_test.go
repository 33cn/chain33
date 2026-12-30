// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types_test

import (
	"bytes"
	"testing"

	"github.com/33cn/chain33/common/address"
	_ "github.com/33cn/chain33/system/address/pq"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

func pqv2TestAddr(t *testing.T, fill byte) string {
	t.Helper()
	d, err := address.LoadDriver(types.PQAddressID, -1)
	require.NoError(t, err)
	addr := d.ToString(bytes.Repeat([]byte{fill}, 32))
	require.NotEmpty(t, addr)
	return addr
}

func TestCheckTxBlockedAccountPQV2Address(t *testing.T) {
	blocked := pqv2TestAddr(t, 0x11)
	normal := pqv2TestAddr(t, 0x22)

	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	restore := cfg.SetBlockedAccountsForTest(0, []string{pqBlockedBtcAddr, blocked})
	t.Cleanup(restore)

	migrate := func(to string) *pqty.PQAction {
		return &pqty.PQAction{
			Ty: pqty.PQActionMigrate,
			Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
				OldAddr: pqNormalBtcAddr, To: to, Amount: 1, Nonce: 1,
			}},
		}
	}

	// 未拉黑的 pq-v2 目标放行
	require.NoError(t, types.CheckTxBlockedAccount(cfg, 0, newPQBlocklistTestTx(t, migrate(normal))))

	// 拉黑的 pq-v2 目标被拒
	err := types.CheckTxBlockedAccount(cfg, 0, newPQBlocklistTestTx(t, migrate(blocked)))
	require.ErrorIs(t, err, types.ErrBlockedAccount)

	// 普通交易 To 指向拉黑的 pq-v2 地址被拒
	tx := &types.Transaction{Execer: []byte("coins"), To: blocked}
	require.ErrorIs(t, types.CheckTxBlockedAccount(cfg, 0, tx), types.ErrBlockedAccount)

	// 20 字节旧地址仍然生效
	err = types.CheckTxBlockedAccount(cfg, 0, newPQBlocklistTestTx(t, migrate(pqBlockedBtcAddr)))
	require.ErrorIs(t, err, types.ErrBlockedAccount)
}

func TestBlockedAccountsRejectMalformedPQV2(t *testing.T) {
	good := pqv2TestAddr(t, 0x33)
	bad := good[:len(good)-1] + "1"
	if bad == good {
		bad = good[:len(good)-1] + "2"
	}
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	require.Panics(t, func() { cfg.SetBlockedAccountsForTest(0, []string{bad}) })
}
