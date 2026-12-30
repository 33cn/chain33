// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package executor

import (
	"strings"
	"testing"

	"github.com/33cn/chain33/client"
	"github.com/33cn/chain33/queue"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	"github.com/stretchr/testify/require"
)

func TestCoinsIsFriendAllowsPQMigrate(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	cfg.SetFork(types.ForkQuantumV1, 0)
	q := queue.New("coins-pq-friend-test")
	q.SetConfig(cfg)
	api, err := client.New(q.Client(), nil)
	require.NoError(t, err)
	dir, stateDB, kvDB := util.CreateTestDB()
	c := newCoins().(*Coins)
	c.SetAPI(api)
	c.SetStateDB(stateDB)
	c.SetLocalDB(kvDB)
	c.SetEnv(1, 123, 1)
	t.Cleanup(func() {
		util.CloseTestDB(dir, stateDB)
		q.Close()
	})

	migrate := &pqty.PQAction{
		Ty: pqty.PQActionMigrate,
		Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
			OldAddr: "old", To: "to", Amount: 1, Nonce: 2,
		}},
	}
	base := &types.Transaction{
		Execer:  []byte(pqty.PQX),
		Payload: types.Encode(migrate),
		Signature: &types.Signature{
			Ty: types.EncodeSignID(types.PQCryptoID, types.PQAddressID),
		},
	}
	require.Equal(t, "migrate", base.ActionName())
	require.True(t, c.IsFriend([]byte("coins"), []byte("mavl-coins-bty-old"), base))

	// Only canonical PQ-signed Migrate may write coin accounts.
	legacy := &types.Transaction{
		Execer:    base.Execer,
		Payload:   base.Payload,
		Signature: &types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 0)},
	}
	require.False(t, c.IsFriend([]byte("coins"), []byte("mavl-coins-bty-old"), legacy))

	enroll := &types.Transaction{
		Execer: []byte(pqty.PQX),
		Payload: types.Encode(&pqty.PQAction{
			Ty:    pqty.PQActionEnroll,
			Value: &pqty.PQAction_Enroll{Enroll: &pqty.PQEnroll{PqPubKey: make([]byte, 32), AlgoID: 1, Nonce: 1}},
		}),
		Signature: base.Signature,
	}
	require.Equal(t, "enroll", enroll.ActionName())
	require.False(t, c.IsFriend([]byte("coins"), []byte("mavl-coins-bty-old"), enroll))
	require.False(t, c.IsFriend([]byte("coins"), []byte("mavl-pq-enroll-old"), base))
}

func TestCoinsIsFriendAllowsPQMigrateWithoutFriendFork(t *testing.T) {
	cfg := types.NewChain33Config(strings.Replace(types.GetDefaultCfgstring(),
		`Title="local"`, `Title="chain33"`, 1))
	cfg.SetFork(types.ForkQuantumV1, 0)
	cfg.SetDappFork("coins", "ForkFriendExecer", types.MaxHeight)
	require.False(t, cfg.IsDappFork(1, "coins", "ForkFriendExecer"))

	q := queue.New("coins-pq-friend-no-legacy-fork-test")
	q.SetConfig(cfg)
	api, err := client.New(q.Client(), nil)
	require.NoError(t, err)
	dir, stateDB, kvDB := util.CreateTestDB()
	c := newCoins().(*Coins)
	c.SetAPI(api)
	c.SetStateDB(stateDB)
	c.SetLocalDB(kvDB)
	c.SetEnv(1, 123, 1)
	t.Cleanup(func() {
		util.CloseTestDB(dir, stateDB)
		q.Close()
	})

	migrate := &types.Transaction{
		Execer: []byte(pqty.PQX),
		Payload: types.Encode(&pqty.PQAction{
			Ty: pqty.PQActionMigrate,
			Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
				OldAddr: "old", To: "to", Amount: 1, Nonce: 2,
			}},
		}),
		Signature: &types.Signature{
			Ty: types.EncodeSignID(types.PQCryptoID, types.PQAddressID),
		},
	}
	require.True(t, c.IsFriend([]byte("coins"), []byte("mavl-coins-bty-old"), migrate),
		"PQ Migrate must not depend on the legacy ForkFriendExecer gate")
}

// ForkQuantumV1 未到高度时，PQ Migrate 不得获得 coins 账户写权限。
func TestCoinsIsFriendRejectsPQMigrateBeforeQuantumV1(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	cfg.SetFork(types.ForkQuantumV1, 5)
	q := queue.New("coins-pq-friend-before-v1-test")
	q.SetConfig(cfg)
	api, err := client.New(q.Client(), nil)
	require.NoError(t, err)
	dir, stateDB, kvDB := util.CreateTestDB()
	c := newCoins().(*Coins)
	c.SetAPI(api)
	c.SetStateDB(stateDB)
	c.SetLocalDB(kvDB)
	c.SetEnv(1, 123, 1)
	t.Cleanup(func() {
		util.CloseTestDB(dir, stateDB)
		q.Close()
	})

	migrate := &types.Transaction{
		Execer: []byte(pqty.PQX),
		Payload: types.Encode(&pqty.PQAction{
			Ty: pqty.PQActionMigrate,
			Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
				OldAddr: "old", To: "to", Amount: 1, Nonce: 2,
			}},
		}),
		Signature: &types.Signature{
			Ty: types.EncodeSignID(types.PQCryptoID, types.PQAddressID),
		},
	}
	require.False(t, c.IsFriend([]byte("coins"), []byte("mavl-coins-bty-old"), migrate),
		"PQ Migrate must not write coin accounts before ForkQuantumV1")
}
