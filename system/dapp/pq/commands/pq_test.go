package commands_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/pluginmgr"
	_ "github.com/33cn/chain33/system/address"
	_ "github.com/33cn/chain33/system/dapp/pq"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func runPQ(url string, args ...string) (string, error) {
	root := &cobra.Command{Use: "chain33-cli", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().String("rpc_laddr", url, "")
	root.PersistentFlags().String("paraName", "user.p.test.", "")
	pluginmgr.AddCmd(root)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs(append([]string{"pq"}, args...))
	err := root.Execute()
	return strings.TrimSpace(out.String()), err
}

func TestPQCommands(t *testing.T) {
	key := strings.Repeat("ab", 32)
	next := strings.Repeat("cd", 32)
	addr := address.PubKeyToAddr(types.PQAddressID, bytes.Repeat([]byte{0xab}, 32))
	const old = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
	for _, tc := range []struct {
		args               []string
		method, exec, name string
		payload            types.Message
	}{
		{[]string{"enroll", "--pubkey", "0x" + key, "--nonce", "1"}, "CreateTransaction", "user.p.test.pq", "Enroll", &pqty.PQEnroll{PqPubKey: bytes.Repeat([]byte{0xab}, 32), AlgoID: 1, Nonce: 1}},
		{[]string{"rotate", "--old", old, "--pubkey", key, "--new-pubkey", next, "--nonce", "9007199254740993"}, "CreateTransaction", "user.p.test.pq", "Rotate", &pqty.PQRotate{OldAddr: old, PqPubKey: bytes.Repeat([]byte{0xab}, 32), NewPQPubKey: bytes.Repeat([]byte{0xcd}, 32), AlgoID: 1, Nonce: 9007199254740993}},
		{[]string{"migrate", "--old", old, "--amount", "0100", "--nonce", "010"}, "CreateTransaction", "user.p.test.pq", "Migrate", &pqty.PQMigrate{OldAddr: old, Amount: 100, Nonce: 10}},
		{[]string{"migrate", "--old", old, "--amount", "1", "--nonce", "4", "--to", addr}, "CreateTransaction", "user.p.test.pq", "Migrate", &pqty.PQMigrate{OldAddr: old, To: addr, Amount: 1, Nonce: 4}},
		{[]string{"enrollment", "--old", old}, "Query", "user.p.test.pq", "GetEnrollment", &types.ReqString{Data: old}},
		{[]string{"usage", "--addr", addr}, "ExecWallet", "wallet", "GetPQSignUsage", &types.ReqString{Data: addr}},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			var req struct {
				Method string
				Params []struct {
					Execer, ActionName, FuncName string
					Payload                      json.RawMessage
				}
			}
			result := `{"unknown":true,"rotationNeeded":true}`
			if tc.method == "CreateTransaction" {
				result = `"0x1234"`
			} else if tc.method == "Query" {
				result = `{"nonce":"9007199254740993"}`
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				fmt.Fprintf(w, `{"result":%s}`, result)
			}))
			out, err := runPQ(srv.URL, tc.args...)
			srv.Close()
			require.NoError(t, err)
			require.Equal(t, "Chain33."+tc.method, req.Method)
			require.Len(t, req.Params, 1)
			p := req.Params[0]
			require.Equal(t, tc.exec, p.Execer)
			if tc.method == "CreateTransaction" {
				require.Equal(t, tc.name, p.ActionName)
				require.Equal(t, "0x1234", out)
			} else {
				require.Equal(t, tc.name, p.FuncName)
				require.JSONEq(t, result, out)
			}
			require.JSONEq(t, string(types.MustPBToJSON(tc.payload)), string(p.Payload))
		})
	}
}

func TestPQRejectsInvalidInput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected RPC") }))
	defer srv.Close()
	key := strings.Repeat("ab", 32)
	const old = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
	for _, args := range [][]string{
		{"enroll", "--pubkey", key, "--nonce", "0"}, {"enroll", "--pubkey", key}, {"enroll", "--pubkey", key[1:], "--nonce", "1"}, {"enroll", "--pubkey", strings.Repeat("xz", 32), "--nonce", "1"},
		{"rotate", "--old", old, "--pubkey", key, "--new-pubkey", "ab", "--nonce", "1"},
		{"migrate", "--old", old, "--amount", "-1", "--nonce", "1"},
		{"migrate", "--old", old, "--amount", "1", "--to", "invalid", "--nonce", "2"},
		{"migrate", "--old", old, "--amount", "1", "--to", "", "--nonce", "2"},
		{"enrollment", "--old", "invalid"},
		{"enrollment", "--old", address.PubKeyToAddr(types.PQAddressID, make([]byte, 32))},
		{"usage", "--addr", "invalid"}, {"enrollment", "--old", ""},
	} {
		_, err := runPQ(srv.URL, args...)
		require.Error(t, err, args)
	}
}
