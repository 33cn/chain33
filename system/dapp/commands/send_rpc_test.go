package commands

import (
	"fmt"
	"os/exec"
	"testing"

	_ "github.com/33cn/chain33/system/address/eth"
	"github.com/spf13/cobra"
)

func testArgValue(args []string, name string) (string, bool) {
	for i, arg := range args {
		if arg == name && i+1 < len(args) {
			return args[i+1], true
		}
		if len(arg) > len(name)+1 && arg[:len(name)+1] == name+"=" {
			return arg[len(name)+1:], true
		}
	}
	return "", false
}

func newTestSendRoot(sendCmd *cobra.Command) *cobra.Command {
	root := &cobra.Command{Use: "test-cli"}
	root.PersistentFlags().String("rpc_laddr", "http://default:8801", "")
	root.PersistentFlags().String("send_rpc_addr", "", "")
	root.PersistentFlags().String("paraName", "", "")
	root.AddCommand(sendCmd)
	return root
}

func TestOneStepSendSplitsLocalAndBroadcastRPC(t *testing.T) {
	cases := []struct {
		name       string
		rootFlags  map[string]string
		params     []string
		wantLocal  string
		wantRemote string
	}{
		{
			name:       "global-flags-before-send",
			rootFlags:  map[string]string{"rpc_laddr": "http://local:8801", "send_rpc_addr": "https://remote/api"},
			params:     []string{"coins", "transfer", "--to", "0xabc", "--amount", "0.001", "-k", "1111111111111111111111111111111111111111111111111111111111111111"},
			wantLocal:  "http://local:8801",
			wantRemote: "https://remote/api",
		},
		{
			name:       "flags-after-send",
			params:     []string{"coins", "transfer", "--to", "0xabc", "--amount", "0.001", "-k", "1111111111111111111111111111111111111111111111111111111111111111", "--rpc_laddr", "http://local:8801", "--send_rpc_addr", "https://remote/api"},
			wantLocal:  "http://local:8801",
			wantRemote: "https://remote/api",
		},
		{
			name:       "no-send-rpc-falls-back-to-rpc-laddr",
			rootFlags:  map[string]string{"rpc_laddr": "http://local:8801"},
			params:     []string{"coins", "transfer", "--to", "0xabc", "--amount", "0.001", "-k", "1111111111111111111111111111111111111111111111111111111111111111"},
			wantLocal:  "http://local:8801",
			wantRemote: "http://local:8801",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sendCmd := OneStepSendCmd()
			root := newTestSendRoot(sendCmd)
			for k, v := range c.rootFlags {
				if err := root.PersistentFlags().Set(k, v); err != nil {
					t.Fatalf("set root flag %s: %v", k, err)
				}
			}

			var calls [][]string
			oldExec := execCmdFunc
			defer func() { execCmdFunc = oldExec }()
			execCmdFunc = func(cmd *exec.Cmd) (string, error) {
				args := append([]string{}, cmd.Args[1:]...)
				calls = append(calls, args)
				if len(args) >= 2 && args[0] == "coins" && args[1] == "transfer" {
					return "rawtx", nil
				}
				if len(args) >= 2 && args[0] == "wallet" && args[1] == "sign" {
					return "signedtx", nil
				}
				if len(args) >= 2 && args[0] == "wallet" && args[1] == "send" {
					return "txhash", nil
				}
				return "", fmt.Errorf("unexpected command: %v", args)
			}

			oneStepSend(sendCmd, "test-cli", append([]string{}, c.params...))

			if len(calls) != 3 {
				t.Fatalf("expected 3 subcommands, got %d: %v", len(calls), calls)
			}
			for i, call := range calls {
				if got, _ := testArgValue(call, "--rpc_laddr"); got != c.wantLocal && i < 2 {
					t.Errorf("call %d rpc_laddr=%q, want %q: %v", i, got, c.wantLocal, call)
				}
			}
			if got, _ := testArgValue(calls[2], "--rpc_laddr"); got != c.wantRemote {
				t.Errorf("send rpc_laddr=%q, want %q: %v", got, c.wantRemote, calls[2])
			}
		})
	}
}

func TestResolveSendRPCAddr(t *testing.T) {
	root := &cobra.Command{Use: "test-cli"}
	root.PersistentFlags().String("rpc_laddr", "http://local:8801", "")
	root.PersistentFlags().String("send_rpc_addr", "", "")
	child := &cobra.Command{Use: "send"}
	root.AddCommand(child)

	if got := resolveSendRPCAddr(child); got != "http://local:8801" {
		t.Fatalf("default send rpc = %q, want local rpc", got)
	}
	if err := root.PersistentFlags().Set("send_rpc_addr", "https://remote/api"); err != nil {
		t.Fatal(err)
	}
	if got := resolveSendRPCAddr(child); got != "https://remote/api" {
		t.Fatalf("send rpc = %q, want remote rpc", got)
	}
}

func TestOneStepSendWithLocalAddress(t *testing.T) {
	sendCmd := OneStepSendCmd()
	root := newTestSendRoot(sendCmd)
	if err := root.PersistentFlags().Set("rpc_laddr", "http://local:8801"); err != nil {
		t.Fatal(err)
	}
	if err := root.PersistentFlags().Set("send_rpc_addr", "https://remote/api"); err != nil {
		t.Fatal(err)
	}
	addr := "0x391274b883161c1a88096d1a95dfb8658d0df5a9"

	var calls [][]string
	oldExec := execCmdFunc
	defer func() { execCmdFunc = oldExec }()
	execCmdFunc = func(cmd *exec.Cmd) (string, error) {
		args := append([]string{}, cmd.Args[1:]...)
		calls = append(calls, args)
		if len(args) >= 2 && args[0] == "coins" {
			return "rawtx", nil
		}
		if len(args) >= 2 && args[0] == "wallet" && args[1] == "sign" {
			return "signedtx", nil
		}
		if len(args) >= 2 && args[0] == "wallet" && args[1] == "send" {
			return "txhash", nil
		}
		return "", fmt.Errorf("unexpected command: %v", args)
	}

	oneStepSend(sendCmd, "test-cli", []string{"coins", "transfer", "--to", addr, "--amount", "0.001", "-k", addr})

	if len(calls) != 3 {
		t.Fatalf("expected 3 subcommands, got %d: %v", len(calls), calls)
	}
	signArgs := calls[1]
	if got, ok := testArgValue(signArgs, "-a"); !ok || got != addr {
		t.Fatalf("sign should use local address -a %s, got args: %v", addr, signArgs)
	}
	if _, ok := testArgValue(signArgs, "-k"); ok {
		t.Fatalf("sign should not pass private key when address is provided: %v", signArgs)
	}
	if got, _ := testArgValue(signArgs, "--rpc_laddr"); got != "http://local:8801" {
		t.Fatalf("sign rpc = %q, want local rpc", got)
	}
	if got, _ := testArgValue(calls[2], "--rpc_laddr"); got != "https://remote/api" {
		t.Fatalf("send rpc = %q, want remote rpc", got)
	}
}
