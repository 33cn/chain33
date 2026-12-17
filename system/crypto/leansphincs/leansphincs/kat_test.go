// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package leansphincs

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// ethlibVectors is the complete EthLib vector file (CC0-1.0) vendored from
// nconsigny/SPHINCS- test/fixtures/leansphincs-layered-ethlib.json.
type ethlibVectors struct {
	KeyGen []struct {
		Name   string  `json:"name"`
		Seed   string  `json:"seed"`
		Output *string `json:"output"`
	} `json:"key_gen"`
	Sign []struct {
		Name    string  `json:"name"`
		Seed    string  `json:"seed"`
		Message string  `json:"message"`
		Output  *string `json:"output"`
	} `json:"sign"`
	Verify []struct {
		Name      string `json:"name"`
		PublicKey string `json:"public_key"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
		Output    *bool  `json:"output"`
	} `json:"verify"`
	LeanKnownAnswer struct {
		SchemeSeed     string   `json:"scheme_seed"`
		Message        string   `json:"message"`
		TaggedSeed     string   `json:"tagged_seed"`
		PublicKey      string   `json:"public_key"`
		Signature      string   `json:"signature"`
		Digest         string   `json:"digest"`
		Idx            uint32   `json:"idx"`
		Leaves         []uint32 `json:"leaves"`
		ForsKey        string   `json:"fors_key"`
		BottomCodeword []byte   `json:"bottom_codeword"`
		BottomLeaf     string   `json:"bottom_leaf"`
		BottomRoot     string   `json:"bottom_root"`
		MiddleCodeword []byte   `json:"middle_codeword"`
		MiddleLeaf     string   `json:"middle_leaf"`
		MiddleRoot     string   `json:"middle_root"`
		TopCodeword    []byte   `json:"top_codeword"`
		TopLeaf        string   `json:"top_leaf"`
		TopRoot        string   `json:"top_root"`
	} `json:"lean_known_answer"`
}

func loadEthlibVectors(t *testing.T) *ethlibVectors {
	t.Helper()
	raw, err := os.ReadFile("testdata/ethlib_vectors.json")
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var fx ethlibVectors
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse vectors: %v", err)
	}
	return &fx
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	s = strings.TrimPrefix(s, "0x")
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

// TestKeyGenEthlibVectors checks key generation against EthLib's key_gen vectors,
// including the rejected seed lengths.
func TestKeyGenEthlibVectors(t *testing.T) {
	fx := loadEthlibVectors(t)
	if len(fx.KeyGen) == 0 {
		t.Fatal("no key_gen vectors")
	}
	for _, c := range fx.KeyGen {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			pk, err := KeyGen(mustHex(t, c.Seed))
			if c.Output == nil {
				if !errors.Is(err, ErrInvalidSeedLen) {
					t.Fatalf("want ErrInvalidSeedLen, got pk=%x err=%v", pk, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("keygen: %v", err)
			}
			if want := mustHex(t, *c.Output); !bytes.Equal(pk, want) {
				t.Fatalf("public key mismatch\n got %x\nwant %x", pk, want)
			}
		})
	}
}

// TestSignEthlibVectors checks deterministic signing against EthLib's sign vectors.
func TestSignEthlibVectors(t *testing.T) {
	fx := loadEthlibVectors(t)
	if len(fx.Sign) == 0 {
		t.Fatal("no sign vectors")
	}
	for _, c := range fx.Sign {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			seed := mustHex(t, c.Seed)
			s, err := NewSigner(seed)
			if c.Output == nil {
				// The negative sign vectors exercise one malformed input each.
				if len(seed) != SeedLen {
					if !errors.Is(err, ErrInvalidSeedLen) {
						t.Fatalf("want ErrInvalidSeedLen, got %v", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("new signer: %v", err)
				}
				if _, err := s.Sign(mustHex(t, c.Message)); !errors.Is(err, ErrInvalidMessageLen) {
					t.Fatalf("want ErrInvalidMessageLen, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("new signer: %v", err)
			}
			sig, err := s.Sign(mustHex(t, c.Message))
			if err != nil {
				t.Fatalf("sign: %v", err)
			}
			if want := mustHex(t, *c.Output); !bytes.Equal(sig, want) {
				t.Fatalf("signature mismatch\n got %x\nwant %x", sig, want)
			}
		})
	}
}

// TestVerifyEthlibVectors checks every accept and reject verdict, and that the
// malformed inputs the vectors report as null are rejected rather than panicking.
func TestVerifyEthlibVectors(t *testing.T) {
	fx := loadEthlibVectors(t)
	if len(fx.Verify) == 0 {
		t.Fatal("no verify vectors")
	}
	for _, c := range fx.Verify {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			got := Verify(mustHex(t, c.PublicKey), mustHex(t, c.Message), mustHex(t, c.Signature))
			want := c.Output != nil && *c.Output
			if got != want {
				t.Fatalf("verify=%v, want %v", got, want)
			}
		})
	}
}

// TestLeanKnownAnswer checks every intermediate value of the Lean known answer, so
// that a divergence points at the primitive that broke rather than at "verify=false".
func TestLeanKnownAnswer(t *testing.T) {
	fx := loadEthlibVectors(t)
	ka := fx.LeanKnownAnswer

	seed := mustHex(t, ka.SchemeSeed)
	if tagged, err := schemeSeed(seed); err != nil {
		t.Fatalf("scheme seed: %v", err)
	} else if !bytes.Equal(tagged, mustHex(t, ka.TaggedSeed)) {
		t.Fatalf("scheme seed mismatch\n got %x\nwant %x", tagged, mustHex(t, ka.TaggedSeed))
	}

	s := newSignerFromSeed(seed)
	if pk, want := s.PublicKey(), mustHex(t, ka.PublicKey); !bytes.Equal(pk, want) {
		t.Fatalf("public key mismatch\n got %x\nwant %x", pk, want)
	}

	sig, err := decodeSignature(mustHex(t, ka.Signature))
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	msg := mustHex(t, ka.Message)
	var root, pp node
	copy(root[:], mustHex(t, ka.PublicKey)[:N])
	copy(pp[:], mustHex(t, ka.PublicKey)[N:])

	d := messageDigest(pp[:], msg, sig.rho)
	if got, want := d[:], mustHex(t, ka.Digest); !bytes.Equal(got, want) {
		t.Fatalf("digest mismatch\n got %x\nwant %x", got, want)
	}
	idx := digestIndex(d[:])
	if idx != ka.Idx {
		t.Fatalf("idx=%d, want %d", idx, ka.Idx)
	}
	leaves := digestLeaves(d[:])
	if len(ka.Leaves) != ForsTrees {
		t.Fatalf("vector has %d leaves, want %d", len(ka.Leaves), ForsTrees)
	}
	for k := range leaves {
		if leaves[k] != ka.Leaves[k] {
			t.Fatalf("leaf[%d]=%d, want %d", k, leaves[k], ka.Leaves[k])
		}
	}

	forsKey := make([]byte, 0, ForsTrees*2*N)
	for k := 0; k < ForsTrees; k++ {
		left, right := treeRecover(pp[:], idx, byte(k), leaves[k], sig.fors[k].secret, sig.fors[k].path[:])
		forsKey = append(forsKey, left[:]...)
		forsKey = append(forsKey, right[:]...)
	}
	if want := mustHex(t, ka.ForsKey); !bytes.Equal(forsKey, want) {
		t.Fatalf("FORS key mismatch\n got %x\nwant %x", forsKey, want)
	}

	for i, want := range []struct {
		name     string
		codeword []byte
		leaf     string
		root     string
	}{
		{"bottom", ka.BottomCodeword, ka.BottomLeaf, ka.BottomRoot},
		{"middle", ka.MiddleCodeword, ka.MiddleLeaf, ka.MiddleRoot},
		{"top", ka.TopCodeword, ka.TopLeaf, ka.TopRoot},
	} {
		k := otsKeyOfIndex(i, idx)
		layerMsg := forsKey
		if i > 0 {
			layerMsg = mustHex(t, []string{"", ka.BottomRoot, ka.MiddleRoot}[i])
		}
		x := encode(pp[:], k, layerMsg, sig.layers[i].counter)
		if x == nil {
			t.Fatalf("%s layer: counter %d is not a codeword", want.name, sig.layers[i].counter)
		}
		if len(want.codeword) != V {
			t.Fatalf("%s vector has %d digits, want %d", want.name, len(want.codeword), V)
		}
		for j := range x {
			if x[j] != want.codeword[j] {
				t.Fatalf("%s codeword[%d]=%d, want %d", want.name, j, x[j], want.codeword[j])
			}
		}
		leaf := otsLeaf(pp[:], k, layerMsg, sig.layers[i].counter, sig.layers[i].values)
		if leaf == nil {
			t.Fatalf("%s layer: no leaf", want.name)
		}
		if got, exp := leaf[:], mustHex(t, want.leaf); !bytes.Equal(got, exp) {
			t.Fatalf("%s leaf mismatch\n got %x\nwant %x", want.name, got, exp)
		}
		r := layerRoot(pp[:], i, idx, layerMsg, &sig.layers[i])
		if r == nil {
			t.Fatalf("%s layer: no root", want.name)
		}
		if got, exp := r[:], mustHex(t, want.root); !bytes.Equal(got, exp) {
			t.Fatalf("%s root mismatch\n got %x\nwant %x", want.name, got, exp)
		}
	}

	// The signer reproduces the pinned signature from the scheme seed.
	got, err := s.Sign(msg)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if want := mustHex(t, ka.Signature); !bytes.Equal(got, want) {
		t.Fatalf("signature from scheme seed mismatch\n got %x\nwant %x", got, want)
	}
	if !Verify(s.PublicKey(), msg, got) {
		t.Fatal("known answer signature does not verify")
	}
}
