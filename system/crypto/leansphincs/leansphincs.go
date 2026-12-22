// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package leansphincs is the CIP-002 post-quantum signature driver: leanSPHINCS-layered
// over Keccak-256, with 32-byte public keys, a 32-byte seed as the secret key and
// 7,740-byte signatures. It registers crypto ID 262 and is meant to be used with the
// pq-v2 address driver (address ID 5).
//
// The seed is expanded into a top tree on first use; the expansion is cached per seed
// because keygen costs about 200k Keccak calls. Keep the process running to reuse it.
package leansphincs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/address/pq"
	spx "github.com/33cn/chain33/system/crypto/leansphincs/leansphincs"
	lru "github.com/hashicorp/golang-lru"
)

const (
	// Name is the crypto driver name.
	Name = "leansphincs"
	// ID is the crypto ID reserved for leanSPHINCS in CIP-002.
	ID = 262
	// PubKeySize is the encoded public key size.
	PubKeySize = spx.PubKeySize
	// SigSize is the encoded signature size, 7,740 bytes.
	SigSize = spx.SigSize
	// SeedSize is the secret key size.
	SeedSize = spx.SeedLen
	// MessageSize is the fixed message size leanSPHINCS signs.
	MessageSize = spx.MessageLen
	// MaxSignatures is the 2^30 per-key signature budget leanSPHINCS-layered is proved for.
	// It is a usage bound, not a hard failure point: the caller has to enforce it.
	MaxSignatures = 1 << 30

	// signerCacheSize bounds the number of expanded keys kept in memory.
	signerCacheSize = 64
)

// ErrInvalidPrivKey is returned for a secret key that is not a 32-byte seed.
var ErrInvalidPrivKey = errors.New("leansphincs: invalid priv key byte")

var (
	signerCache     *lru.Cache
	signerCacheOnce sync.Once
)

// signerOf returns the expanded signer of seed, caching it.
func signerOf(seed []byte) (*spx.Signer, error) {
	signerCacheOnce.Do(func() {
		var err error
		signerCache, err = lru.New(signerCacheSize)
		if err != nil {
			panic(err)
		}
	})
	key := string(seed)
	if v, ok := signerCache.Get(key); ok {
		return v.(*spx.Signer), nil
	}
	s, err := spx.NewSigner(seed)
	if err != nil {
		return nil, err
	}
	signerCache.Add(key, s)
	return s, nil
}

// MessageHash returns the 32-byte message leanSPHINCS signs: the Keccak-256 hash of
// msg, regardless of its length. Transaction signing passes the CIP-002 preimage
// through TxSignMessage before this hash is applied.
func MessageHash(msg []byte) []byte {
	sum := spx.Keccak256(msg)
	return sum[:]
}

// pqTxDomain is the domain separation tag of CIP-002 section 4.3.1.
var pqTxDomain = []byte("C33-PQ-TX-v1")

// PrecompileInputSize is the fixed EIP-8141 LEANSPHINCS_VERIFIER input size:
// key(32) || msg(32) || signature(7,740), 7,804 bytes in total.
const PrecompileInputSize = PubKeySize + MessageSize + SigSize

// VerifyPrecompile verifies a PQVERIFY precompile input laid out like
// EIP-8141's LEANSPHINCS_VERIFIER: key(32) || msg(32) || sig(7,740). msg is
// the 32-byte digest handed to leanSPHINCS; it is not hashed again here.
// The EVM plugin can call this helper from its precompile after enforcing its
// own fork activation and gas accounting.
func VerifyPrecompile(input []byte) bool {
	if len(input) != PrecompileInputSize {
		return false
	}
	pk := input[:PubKeySize]
	msg := input[PubKeySize : PubKeySize+MessageSize]
	sig := input[PubKeySize+MessageSize:]
	return spx.Verify(pk, msg, sig)
}

// PQTxPreimage returns the preimage of a CIP-002 PQ transaction digest:
// "C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes, both integers
// little endian. The driver hashes it with MessageHash to produce PQTxMsg.
func PQTxPreimage(ty, chainID int32, unsignedTx []byte) []byte {
	var prefix [8]byte
	binary.LittleEndian.PutUint32(prefix[:4], uint32(ty))
	binary.LittleEndian.PutUint32(prefix[4:], uint32(chainID))
	out := make([]byte, 0, len(pqTxDomain)+len(prefix)+len(unsignedTx))
	out = append(out, pqTxDomain...)
	out = append(out, prefix[:]...)
	out = append(out, unsignedTx...)
	return out
}

// PQTxMsg returns the 32-byte message a PQ transaction signs:
// keccak256("C33-PQ-TX-v1" ‖ uint32(Ty) ‖ uint32(chainID) ‖ unsignedTxBytes), both
// integers little endian. Binding Ty and chainID keeps a signature from being
// replayed under another address type or chain.
func PQTxMsg(ty, chainID int32, unsignedTx []byte) []byte {
	sum := spx.Keccak256(PQTxPreimage(ty, chainID, unsignedTx))
	return sum[:]
}

// Driver implements crypto.Crypto for leanSPHINCS.
type Driver struct{}

// TxSignMessage implements crypto.TxSignMessageBuilder. It returns the CIP-002
// transaction preimage, so MessageHash(TxSignMessage(...)) is PQTxMsg.
func (d Driver) TxSignMessage(ctx crypto.TxSignContext, msg []byte) []byte {
	return PQTxPreimage(ctx.Ty, ctx.ChainID, msg)
}

var _ crypto.TxSignMessageBuilder = Driver{}

// SignatureSize implements crypto.SignSizeReporter. A PQ signature is 7,740 bytes,
// far larger than the fixed allowance GetRealFee uses for an unreported driver.
func (d Driver) SignatureSize() int { return SigSize }

// PubkeySize implements crypto.SignSizeReporter: the public key is root ‖ P.
func (d Driver) PubkeySize() int { return PubKeySize }

var _ crypto.SignSizeReporter = Driver{}

// SignTyAddressIDOffset is the address ID offset used by types.EncodeSignID. The
// crypto package cannot import types, so the canonical type is assembled here. It is
// exported so tests and callers can share the same offset.
const SignTyAddressIDOffset = 12

// ValidSignTy implements crypto.SignTyBinder. A leanSPHINCS signature is only valid
// with the canonical CIP-002 signature type: crypto ID ID and pq-v2 address ID
// pq.AddressID. Relabeling it with another address id would derive a legacy address
// from the same public key.
func (d Driver) ValidSignTy(ty int32) bool {
	return ty == (pq.AddressID<<SignTyAddressIDOffset)|ID
}

var _ crypto.SignTyBinder = Driver{}

// IsQuantumSafe implements crypto.QuantumSafeSigner: leanSPHINCS is a post-quantum
// signature algorithm.
func (d Driver) IsQuantumSafe() bool { return true }

var _ crypto.QuantumSafeSigner = Driver{}

// GenKey generates a secret key from the CSPRNG.
func (d Driver) GenKey() (crypto.PrivKey, error) {
	var seed [SeedSize]byte
	copy(seed[:], crypto.CRandBytes(SeedSize))
	return PrivKeyLeansphincs(seed), nil
}

// PrivKeyFromBytes converts a 32-byte seed to a secret key.
func (d Driver) PrivKeyFromBytes(b []byte) (crypto.PrivKey, error) {
	if len(b) != SeedSize {
		return nil, ErrInvalidPrivKey
	}
	var seed [SeedSize]byte
	copy(seed[:], b)
	return PrivKeyLeansphincs(seed), nil
}

// PubKeyFromBytes converts a 32-byte public key, root ‖ P.
func (d Driver) PubKeyFromBytes(b []byte) (crypto.PubKey, error) {
	if len(b) != PubKeySize {
		return nil, errors.New("leansphincs: invalid pub key byte")
	}
	var pub PubKeyLeansphincs
	copy(pub[:], b)
	return pub, nil
}

// SignatureFromBytes converts a 7,740-byte signature.
func (d Driver) SignatureFromBytes(b []byte) (crypto.Signature, error) {
	if len(b) != SigSize {
		return nil, spx.ErrInvalidSignatureLen
	}
	sig := make(SignatureLeansphincs, len(b))
	copy(sig, b)
	return sig, nil
}

// Validate checks a message, public key and signature triple.
func (d Driver) Validate(msg, pub, sig []byte) error {
	return crypto.BasicValidation(d, msg, pub, sig)
}

// PrivKeyLeansphincs is a leanSPHINCS secret key: the 32-byte seed S_0.
type PrivKeyLeansphincs [SeedSize]byte

// Bytes returns the seed.
func (privKey PrivKeyLeansphincs) Bytes() []byte {
	s := make([]byte, SeedSize)
	copy(s, privKey[:])
	return s
}

// Sign hashes msg with Keccak-256 and signs the resulting 32-byte message. The
// signature is empty when the key cannot be expanded, because the crypto.PrivKey
// interface has no error return.
func (privKey PrivKeyLeansphincs) Sign(msg []byte) crypto.Signature {
	signer, err := signerOf(privKey[:])
	if err != nil {
		return SignatureLeansphincs(nil)
	}
	sig, err := signer.Sign(MessageHash(msg))
	if err != nil {
		return SignatureLeansphincs(nil)
	}
	return SignatureLeansphincs(sig)
}

// PubKey returns the public key root ‖ P.
func (privKey PrivKeyLeansphincs) PubKey() crypto.PubKey {
	var pub PubKeyLeansphincs
	signer, err := signerOf(privKey[:])
	if err != nil {
		return pub
	}
	copy(pub[:], signer.PublicKey())
	return pub
}

// Equals reports whether two secret keys are the same seed.
func (privKey PrivKeyLeansphincs) Equals(other crypto.PrivKey) bool {
	if otherKey, ok := other.(PrivKeyLeansphincs); ok {
		return bytes.Equal(privKey[:], otherKey[:])
	}
	return false
}

// String never prints the seed.
func (privKey PrivKeyLeansphincs) String() string {
	return "PrivKeyLeansphincs{*****}"
}

// PubKeyLeansphincs is a leanSPHINCS public key: root(16) ‖ P(16).
type PubKeyLeansphincs [PubKeySize]byte

// Bytes returns the encoded public key.
func (pubKey PubKeyLeansphincs) Bytes() []byte {
	s := make([]byte, PubKeySize)
	copy(s, pubKey[:])
	return s
}

// VerifyBytes reports whether sig is a valid signature of msg under this key.
func (pubKey PubKeyLeansphincs) VerifyBytes(msg []byte, sig crypto.Signature) bool {
	sigSpx, ok := sig.(SignatureLeansphincs)
	if !ok {
		return false
	}
	return spx.Verify(pubKey[:], MessageHash(msg), sigSpx)
}

// KeyString returns the hex encoding, used as a map key.
func (pubKey PubKeyLeansphincs) KeyString() string {
	return fmt.Sprintf("%X", pubKey[:])
}

// String returns the hex encoding.
func (pubKey PubKeyLeansphincs) String() string {
	return fmt.Sprintf("PubKeyLeansphincs{%X}", pubKey[:])
}

// Equals reports whether two public keys are the same.
func (pubKey PubKeyLeansphincs) Equals(other crypto.PubKey) bool {
	if otherKey, ok := other.(PubKeyLeansphincs); ok {
		return bytes.Equal(pubKey[:], otherKey[:])
	}
	return false
}

// SignatureLeansphincs is a 7,740-byte leanSPHINCS signature.
type SignatureLeansphincs []byte

// Bytes returns the signature bytes.
func (sig SignatureLeansphincs) Bytes() []byte {
	s := make([]byte, len(sig))
	copy(s, sig)
	return s
}

// IsZero reports whether the signature is empty.
func (sig SignatureLeansphincs) IsZero() bool { return len(sig) == 0 }

// String returns a fingerprint, not the whole 7.7 KB signature.
func (sig SignatureLeansphincs) String() string {
	fingerprint := make([]byte, 0, 32)
	if len(sig) > 32 {
		fingerprint = append(fingerprint, sig[:32]...)
	} else {
		fingerprint = append(fingerprint, sig...)
	}
	return fmt.Sprintf("/%X.../", fingerprint)
}

// Equals reports whether two signatures are the same.
func (sig SignatureLeansphincs) Equals(other crypto.Signature) bool {
	if otherSig, ok := other.(SignatureLeansphincs); ok {
		return bytes.Equal(sig, otherSig)
	}
	return false
}

func init() {
	// CIP-002 stage A changes the accepted transaction set, so the driver stays
	// disabled until an operator lists it in crypto.enableTypes (and, if desired,
	// sets its activation height in crypto.enableHeight).
	crypto.Register(Name, &Driver{}, crypto.WithRegOptionTypeID(ID), crypto.WithRegOptionDefaultDisable())
}
