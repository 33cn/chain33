// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package commands exposes the CIP-002 migration executor and wallet usage.
package commands

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/rpc/jsonclient"
	rpctypes "github.com/33cn/chain33/rpc/types"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	"github.com/spf13/cobra"
)

// PQCmd builds unsigned transactions and reads enrollment and local wallet state.
func PQCmd() *cobra.Command {
	root := &cobra.Command{Use: pqty.PQX, Short: "Post-quantum account migration"}
	enroll := &cobra.Command{Use: "enroll", Short: "Create an unsigned first enrollment (sign with the legacy key)"}
	rotate := &cobra.Command{Use: "rotate", Short: "Create an unsigned key rotation (sign with the enrolled PQ key)"}
	migrate := &cobra.Command{Use: "migrate", Short: "Create an unsigned native coin migration (sign with the enrolled PQ key)"}
	enrollment := &cobra.Command{Use: "enrollment", Short: "Query enrollment by legacy address"}
	usage := &cobra.Command{Use: "usage", Short: "Query the connected wallet's PQ signature counter"}
	for _, cmd := range []*cobra.Command{enroll, rotate, migrate} {
		cmd.Flags().String("nonce", "", "Decimal action nonce, strictly greater than the stored nonce")
		cmd.MarkFlagRequired("nonce")
	}
	for _, cmd := range []*cobra.Command{rotate, migrate, enrollment} {
		cmd.Flags().String("old", "", "Legacy address")
		cmd.MarkFlagRequired("old")
	}
	for _, cmd := range []*cobra.Command{enroll, rotate} {
		cmd.Flags().String("pubkey", "", "PQ public key (32 bytes, hex; current key for rotation)")
		cmd.MarkFlagRequired("pubkey")
	}
	rotate.Flags().String("new-pubkey", "", "Replacement PQ public key (32 bytes, hex)")
	rotate.MarkFlagRequired("new-pubkey")
	migrate.Flags().String("amount", "", "Decimal integer amount in the smallest native coin unit")
	migrate.MarkFlagRequired("amount")
	migrate.Flags().String("to", "", "Destination pq-v2 address (default: signer's address)")
	usage.Flags().String("addr", "", "pq-v2 address")
	usage.MarkFlagRequired("addr")
	for _, cmd := range []*cobra.Command{enroll, rotate, migrate, enrollment, usage} {
		cmd.Args = cobra.NoArgs
		cmd.RunE = runPQ
		root.AddCommand(cmd)
	}
	return root
}

func publicKey(cmd *cobra.Command, name string) ([]byte, error) {
	value, _ := cmd.Flags().GetString(name)
	key, err := hex.DecodeString(strings.TrimPrefix(value, "0x"))
	if err != nil || len(key) != leansphincs.PubKeySize {
		return nil, fmt.Errorf("--%s: %w", name, pqty.ErrInvalidPQPublicKey)
	}
	return key, nil
}

func validatePQ(addr string) error {
	driver, err := address.LoadDriver(types.PQAddressID, -1)
	if err != nil {
		return err
	}
	return driver.ValidateAddr(addr)
}

func runPQ(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	url, _ := flags.GetString("rpc_laddr")
	para, _ := flags.GetString("paraName")
	exec := util.GetParaExecName(para, pqty.PQX)
	client, err := jsonclient.NewJSONClient(url)
	if err != nil {
		return err
	}
	old, _ := flags.GetString("old")
	if flags.Lookup("old") != nil {
		id, err := address.GetAddressType(old)
		if err != nil || id == types.PQAddressID {
			return fmt.Errorf("--old: %w", types.ErrInvalidAddress)
		}
	}
	var result json.RawMessage
	switch cmd.Name() {
	case "usage":
		addr, _ := flags.GetString("addr")
		if err := validatePQ(addr); err != nil {
			return err
		}
		req := &rpctypes.ChainExecutor{Driver: "wallet", FuncName: "GetPQSignUsage", Payload: types.MustPBToJSON(&types.ReqString{Data: addr})}
		err = client.Call("Chain33.ExecWallet", req, &result)
	case "enrollment":
		req := &rpctypes.Query4Jrpc{Execer: exec, FuncName: "GetEnrollment", Payload: types.MustPBToJSON(&types.ReqString{Data: old})}
		err = client.Call("Chain33.Query", req, &result)
	default:
		action, payload, err := actionPayload(cmd, old)
		if err != nil {
			return err
		}
		req := &rpctypes.CreateTxIn{Execer: exec, ActionName: action, Payload: types.MustPBToJSON(payload)}
		var tx string
		if err := client.Call("Chain33.CreateTransaction", req, &tx); err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), tx)
		return err
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), string(result))
	return err
}

func actionPayload(cmd *cobra.Command, old string) (string, types.Message, error) {
	rawNonce, _ := cmd.Flags().GetString("nonce")
	nonce, err := strconv.ParseUint(rawNonce, 10, 64)
	if err != nil || nonce == 0 {
		return "", nil, pqty.ErrNonceTooLow
	}
	if cmd.Name() == "migrate" {
		rawAmount, _ := cmd.Flags().GetString("amount")
		amount, err := strconv.ParseInt(rawAmount, 10, 64)
		if err != nil || amount <= 0 {
			return "", nil, types.ErrAmount
		}
		to, _ := cmd.Flags().GetString("to")
		if cmd.Flags().Changed("to") && validatePQ(to) != nil {
			return "", nil, pqty.ErrInvalidMigrateDestination
		}
		return "Migrate", &pqty.PQMigrate{OldAddr: old, To: to, Amount: amount, Nonce: nonce}, nil
	}
	key, err := publicKey(cmd, "pubkey")
	if err != nil {
		return "", nil, err
	}
	if cmd.Name() == "enroll" {
		return "Enroll", &pqty.PQEnroll{PqPubKey: key, AlgoID: pqty.AlgoLeanSPHINCS, Nonce: nonce}, nil
	}
	next, err := publicKey(cmd, "new-pubkey")
	if err != nil {
		return "", nil, err
	}
	return "Rotate", &pqty.PQRotate{OldAddr: old, PqPubKey: key, NewPQPubKey: next, AlgoID: pqty.AlgoLeanSPHINCS, Nonce: nonce}, nil
}
