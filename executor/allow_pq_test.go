package executor

import (
	"strings"
	"testing"
	"time"

	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

func newPQAllowTestExecutor(t *testing.T, coinExec string, v1Height int64) *executor {
	t.Helper()
	cfgstring := strings.Replace(types.GetDefaultCfgstring(), `Title="local"`,
		"Title=\"chain33\"\nCoinExec=\""+coinExec+"\"", 1)
	exect, q := initEnv(cfgstring)
	t.Cleanup(q.Close)
	cfg := exect.client.GetConfig()
	cfg.SetFork(types.ForkQuantumV1, v1Height)
	ctx := &executorCtx{height: 1, blocktime: time.Now().Unix(), difficulty: 1}
	return newExecutor(ctx, exect, nil, nil, nil)
}

func pqAllowMigrateTx() *types.Transaction {
	action := &pqty.PQAction{
		Ty: pqty.PQActionMigrate,
		Value: &pqty.PQAction_Migrate{Migrate: &pqty.PQMigrate{
			OldAddr: "old", To: "to", Amount: 1, Nonce: 2,
		}},
	}
	return &types.Transaction{
		Execer:  []byte(pqty.PQX),
		Payload: types.Encode(action),
		Signature: &types.Signature{
			Ty: types.EncodeSignID(types.PQCryptoID, types.PQAddressID),
		},
	}
}

// TestIsAllowKeyWritePQMigrateCustomCoinExec 确认 Migrate 写币账户的 friend 权限对
// 自定义 coinExec（如 coinsx）同样生效，而不是只认默认的 mavl-coins- 前缀。
func TestIsAllowKeyWritePQMigrateCustomCoinExec(t *testing.T) {
	ex := newPQAllowTestExecutor(t, "coinsx", 0)
	tx := pqAllowMigrateTx()
	require.Equal(t, "migrate", tx.ActionName())

	require.True(t, isAllowKeyWrite(ex, []byte("mavl-coinsx-bty-old"), []byte("pq"), tx, 0))
	require.False(t, isAllowKeyWrite(ex, []byte("mavl-token-bty-old"), []byte("pq"), tx, 0))

	legacy := pqAllowMigrateTx()
	legacy.Signature = &types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 0)}
	require.False(t, isAllowKeyWrite(ex, []byte("mavl-coinsx-bty-old"), []byte("pq"), legacy, 0))
}

// TestIsAllowKeyWritePQMigrateNeedsQuantumV1 确认 ForkQuantumV1 之前不授予该权限。
func TestIsAllowKeyWritePQMigrateNeedsQuantumV1(t *testing.T) {
	ex := newPQAllowTestExecutor(t, "coinsx", 100)
	tx := pqAllowMigrateTx()
	require.False(t, isAllowKeyWrite(ex, []byte("mavl-coinsx-bty-old"), []byte("pq"), tx, 0))
}
