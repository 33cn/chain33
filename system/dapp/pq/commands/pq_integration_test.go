//go:build integration

package commands_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/33cn/chain33/common/address"
	_ "github.com/33cn/chain33/system"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util/testnode"
	"github.com/stretchr/testify/require"
)

func TestPQNode(t *testing.T) {
	cfg := testnode.GetDefaultConfig()
	// The local config has already initialized its forks; explicitly enable
	// both drivers as well as the executor for this test node only.
	cfg.SetFork(types.ForkQuantumV1, 0)
	cfg.GetModuleConfig().Address.EnableHeight["pq"] = 0
	cfg.GetModuleConfig().Crypto.EnableTypes = []string{"secp256k1", "leansphincs"}
	cfg.GetModuleConfig().Crypto.EnableHeight["leansphincs"] = 0
	node := testnode.NewWithConfig(cfg, nil)
	defer node.Close()
	node.Listen()
	url := "http://" + cfg.GetModuleConfig().RPC.JrpcBindAddr
	key := bytes.Repeat([]byte{0xab}, 32)
	addr := address.PubKeyToAddr(types.PQAddressID, key)
	out, err := runPQ(url, "usage", "--addr", addr)
	require.NoError(t, err)
	var usage types.ReplyPQSignUsage
	require.NoError(t, types.JSONToPB([]byte(out), &usage))
	require.Equal(t, addr, usage.Addr)
	require.True(t, usage.Unknown && usage.RotationNeeded)
	require.NoError(t, node.SendHot())
	tx, err := runPQ(url, "enroll", "--paraName=", "--pubkey", strings.Repeat("ab", 32), "--nonce", "1")
	require.NoError(t, err)
	hash, err := node.SendAndSign(node.GetHotKey(), tx)
	require.NoError(t, err)
	info, err := node.WaitTx(hash)
	require.NoError(t, err)
	require.Equal(t, int32(types.ExecOk), info.Receipt.Ty)
	out, err = runPQ(url, "enrollment", "--paraName=", "--old", node.GetHotAddress())
	require.NoError(t, err)
	var enrollment pqty.PQEnrollment
	require.NoError(t, types.JSONToPB([]byte(out), &enrollment))
	require.Equal(t, key, enrollment.PqPubKey)
	require.Equal(t, uint64(1), enrollment.Nonce)
}
