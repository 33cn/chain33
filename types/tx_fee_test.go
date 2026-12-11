package types_test

import (
	"bytes"
	"sync"
	"testing"

	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system/address"
	_ "github.com/33cn/chain33/system/crypto/init"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

// testBigSigCryptoID is a manual type id outside the range used by the built-in drivers.
const testBigSigCryptoID = 4002

// A post-quantum signature is orders of magnitude larger than the fixed allowance
// GetRealFee adds for an unsigned transaction, so the fee computed before signing has to
// be based on the sizes the driver actually produces.
const (
	testBigSigSize = 7740
	testBigPubSize = 32
)

var registerBigSigOnce sync.Once

// bigSigCrypto is a deterministic stand-in for a driver with a large fixed-size signature.
// It is not a real signature scheme: Validate only checks the shape and that the signature
// commits to the message.
type bigSigCrypto struct{}

func (bigSigCrypto) GenKey() (crypto.PrivKey, error) {
	seed := common.Sha256([]byte("big-signature-test-key"))
	pub := common.Sha256(seed)
	return bigSigPriv{seed: seed, pub: pub}, nil
}

func (bigSigCrypto) SignatureFromBytes(b []byte) (crypto.Signature, error) {
	return bigSigSignature(b), nil
}

func (bigSigCrypto) PrivKeyFromBytes(b []byte) (crypto.PrivKey, error) {
	return bigSigPriv{seed: b, pub: common.Sha256(b)}, nil
}

func (c bigSigCrypto) PubKeyFromBytes(b []byte) (crypto.PubKey, error) {
	return bigSigPub(b), nil
}

func (bigSigCrypto) Validate(msg, pub, sig []byte) error {
	return verifyBigSig(msg, pub, sig)
}

// SignatureSize and PubkeySize implement crypto.SignSizeReporter.
func (bigSigCrypto) SignatureSize() int { return testBigSigSize }

func (bigSigCrypto) PubkeySize() int { return testBigPubSize }

type bigSigPriv struct {
	seed []byte
	pub  []byte
}

func (p bigSigPriv) Bytes() []byte { return p.seed }

func (p bigSigPriv) PubKey() crypto.PubKey { return bigSigPub(p.pub) }

func (p bigSigPriv) Sign(msg []byte) crypto.Signature {
	sig := make([]byte, testBigSigSize)
	copy(sig, common.Sha256(msg))
	return bigSigSignature(sig)
}

func (p bigSigPriv) Equals(other crypto.PrivKey) bool {
	return bytes.Equal(p.Bytes(), other.Bytes())
}

type bigSigPub []byte

func (p bigSigPub) Bytes() []byte { return p }

func (p bigSigPub) KeyString() string { return string(p) }

func (p bigSigPub) VerifyBytes(msg []byte, sig crypto.Signature) bool {
	return verifyBigSig(msg, p, sig.Bytes()) == nil
}

func (p bigSigPub) Equals(other crypto.PubKey) bool { return bytes.Equal(p, other.Bytes()) }

type bigSigSignature []byte

func (s bigSigSignature) Bytes() []byte { return s }

func (s bigSigSignature) IsZero() bool { return len(s) == 0 }

func (s bigSigSignature) String() string { return string(s) }

func (s bigSigSignature) Equals(other crypto.Signature) bool {
	return bytes.Equal(s, other.Bytes())
}

func verifyBigSig(msg, pub, sig []byte) error {
	if len(pub) != testBigPubSize || len(sig) != testBigSigSize {
		return crypto.ErrSign
	}
	if !bytes.Equal(sig[:common.Sha256Len], common.Sha256(msg)) {
		return crypto.ErrSign
	}
	return nil
}

func registerBigSigDriver() {
	registerBigSigOnce.Do(func() {
		crypto.Register("testBigSig", bigSigCrypto{}, crypto.WithRegOptionTypeID(testBigSigCryptoID))
	})
}

func TestSignSizeHintReportsDriverSizes(t *testing.T) {
	registerBigSigDriver()

	sigLen, pubLen, ok := types.SignSizeHint("", types.EncodeSignID(testBigSigCryptoID, 2))
	require.True(t, ok)
	require.Equal(t, testBigSigSize, sigLen)
	require.Equal(t, testBigPubSize, pubLen)
}

func TestSignSizeHintIsUnknownForSilentDrivers(t *testing.T) {
	registerBigSigDriver()

	// secp256k1 does not report its sizes, so callers keep the legacy allowance.
	_, _, ok := types.SignSizeHint("", types.EncodeSignID(types.SECP256K1, 2))
	require.False(t, ok)

	// An unregistered crypto driver cannot report anything either.
	_, _, ok = types.SignSizeHint("", types.EncodeSignID(testBigSigCryptoID+1, 2))
	require.False(t, ok)

	// The size is a property of the crypto driver, so any address id it is paired with
	// reports the same lengths; rewriting Ty must not change the fee estimate either.
	sigLen, pubLen, ok := types.SignSizeHint("", types.EncodeSignID(testBigSigCryptoID, 4))
	require.True(t, ok)
	require.Equal(t, testBigSigSize, sigLen)
	require.Equal(t, testBigPubSize, pubLen)
}

func TestGetRealFeeBySignIDMatchesSignedTransaction(t *testing.T) {
	registerBigSigDriver()

	const minFee = 100000
	signID := types.EncodeSignID(testBigSigCryptoID, 2)

	tx := &types.Transaction{Execer: []byte("coins"), Payload: []byte("big-signature-payload"), Fee: 1}
	unsignedFee, err := tx.GetRealFee(minFee)
	require.NoError(t, err)

	preSignFee, err := tx.GetRealFeeBySignID(signID, minFee)
	require.NoError(t, err)

	cr, err := crypto.Load(types.GetSignName("", int(signID)), -1)
	require.NoError(t, err)
	priv, err := cr.GenKey()
	require.NoError(t, err)
	tx.Sign(signID, priv)
	require.Len(t, tx.GetSignature().GetSignature(), testBigSigSize)

	signedFee, err := tx.GetRealFee(minFee)
	require.NoError(t, err)

	require.Equal(t, signedFee, preSignFee, "fee computed before signing must cover the signature")
	require.Greater(t, preSignFee, unsignedFee, "the legacy allowance must not be enough for a large signature")
}

func TestGetRealFeeBySignIDKeepsLegacyBehaviourWhenUnsized(t *testing.T) {
	const minFee = 100000
	tx := &types.Transaction{Execer: []byte("coins"), Payload: []byte("payload"), Fee: 1}

	want, err := tx.GetRealFee(minFee)
	require.NoError(t, err)
	got, err := tx.GetRealFeeBySignID(types.EncodeSignID(types.SECP256K1, 2), minFee)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestGetRealFeeBySignIDUsesRealSignatureWhenPresent(t *testing.T) {
	registerBigSigDriver()

	const minFee = 100000
	signID := types.EncodeSignID(testBigSigCryptoID, 2)

	cr, err := crypto.Load(types.GetSignName("", int(signID)), -1)
	require.NoError(t, err)
	priv, err := cr.GenKey()
	require.NoError(t, err)

	tx := &types.Transaction{Execer: []byte("coins"), Payload: []byte("payload"), Fee: 1}
	tx.Sign(signID, priv)

	want, err := tx.GetRealFee(minFee)
	require.NoError(t, err)
	got, err := tx.GetRealFeeBySignID(signID, minFee)
	require.NoError(t, err)
	require.Equal(t, want, got)
}
