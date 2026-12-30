package commands

import (
	"encoding/hex"
	"io"
	"math/big"
	"os"
	"strings"
	"testing"

	ethcommon "github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
)

func TestSignRawTxEthRawRejectsAddressOnly(t *testing.T) {
	to := ethcommon.HexToAddress("0x1032d72d6c7ffc6a96ea5407d4cab689293643b6")
	tx := ethtypes.NewTx(&ethtypes.LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(1),
		Gas:      21000,
		To:       &to,
		Value:    big.NewInt(0),
	})
	raw, err := tx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	cmd := SignRawTxCmd()
	if err := cmd.Flags().Set("data", hex.EncodeToString(raw)); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Flags().Set("addr", "0x391274b883161c1a88096d1a95dfb8658d0df5a9"); err != nil {
		t.Fatal(err)
	}

	oldStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	signRawTx(cmd, nil)
	_ = w.Close()
	os.Stderr = oldStderr
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "eth raw transaction") || !strings.Contains(string(out), "private key") {
		t.Fatalf("expected clear eth raw transaction private-key error, got: %q", string(out))
	}
}
