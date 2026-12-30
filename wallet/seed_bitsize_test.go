package wallet

import (
	"strings"
	"testing"

	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/wallet/bipwallet"
)

func TestCreateSeedWithBitsize(t *testing.T) {
	cases := []struct {
		lang    int32
		bitsize int32
		words   int
	}{
		{0, 128, 12},
		{0, 0, 15},
		{0, 160, 15},
		{0, 256, 24},
		{1, 128, 12},
	}
	for _, c := range cases {
		seed, err := CreateSeedWithBitsize("", c.lang, c.bitsize)
		if err != nil {
			t.Fatalf("lang=%d bitsize=%d CreateSeedWithBitsize err: %v", c.lang, c.bitsize, err)
		}
		if got := len(strings.Fields(seed)); got != c.words {
			t.Fatalf("lang=%d bitsize=%d words=%d, want %d", c.lang, c.bitsize, got, c.words)
		}
		if c.lang == 0 {
			ok, err := VerifySeed(seed, int(types.SECP256K1), bipwallet.TypeBty)
			if err != nil || !ok {
				t.Fatalf("bitsize=%d generated seed invalid: ok=%v err=%v", c.bitsize, ok, err)
			}
		}
	}
}

func TestCreateSeedWithBitsizeInvalid(t *testing.T) {
	for _, bitsize := range []int32{64, 120, 129, 288} {
		if _, err := CreateSeedWithBitsize("", 0, bitsize); err == nil {
			t.Fatalf("bitsize=%d should fail", bitsize)
		}
	}
}

func TestGenSeedBitsize(t *testing.T) {
	w := &Wallet{}
	msg, err := w.On_GenSeed(&types.GenSeedLang{Lang: 0, Bitsize: 128})
	if err != nil {
		t.Fatalf("On_GenSeed bitsize=128 err: %v", err)
	}
	reply, ok := msg.(*types.ReplySeed)
	if !ok {
		t.Fatalf("On_GenSeed returned %T, want *types.ReplySeed", msg)
	}
	if got := len(strings.Fields(reply.Seed)); got != 12 {
		t.Fatalf("On_GenSeed bitsize=128 words=%d, want 12", got)
	}

	reply, err = w.GenSeed(0)
	if err != nil {
		t.Fatalf("GenSeed default err: %v", err)
	}
	if got := len(strings.Fields(reply.Seed)); got != 15 {
		t.Fatalf("GenSeed default words=%d, want 15", got)
	}
}
