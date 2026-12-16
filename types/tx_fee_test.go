package types_test

import (
	"bytes"
	"math"
	"sync"
	"testing"

	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system/address"
	_ "github.com/33cn/chain33/system/crypto/btcscript"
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

	builtIns := []struct {
		name   string
		sigLen int
		pubLen int
	}{
		{"secp256k1", 72, 33},
		{"secp256k1eth", 65, 65},
		{"ed25519", 64, 32},
		{"sm2", 72, 33},
		{"secp256r1", 72, 33},
	}
	for _, tc := range builtIns {
		signID := types.EncodeSignID(int32(types.GetSignType("", tc.name)), 2)
		sigLen, pubLen, ok := types.SignSizeHint("", signID)
		require.True(t, ok, tc.name)
		require.Equal(t, tc.sigLen, sigLen, tc.name)
		require.Equal(t, tc.pubLen, pubLen, tc.name)
	}
}

func TestSignSizeHintIsUnknownForUnregisteredDriver(t *testing.T) {
	registerBigSigDriver()

	// An unregistered crypto driver cannot report anything either.
	_, _, ok := types.SignSizeHint("", types.EncodeSignID(testBigSigCryptoID+1, 2))
	require.False(t, ok)

	// The size is a property of the crypto driver, so any address id it is paired with
	// reports the same lengths; rewriting Ty must not change the fee estimate either.
	sigLen, pubLen, ok := types.SignSizeHint("", types.EncodeSignID(testBigSigCryptoID, 4))
	require.True(t, ok)
	require.Equal(t, testBigSigSize, sigLen)
	require.Equal(t, testBigPubSize, pubLen)
}

func TestGetRealFeeMatchesSignedTransactionWithSignatureTypeHint(t *testing.T) {
	registerBigSigDriver()

	const minFee = 100000
	signID := types.EncodeSignID(testBigSigCryptoID, 2)

	unsigned := &types.Transaction{
		Execer:  []byte("coins"),
		Payload: []byte("big-signature-payload"),
		Expire:  1700000000,
	}
	unsignedFee, err := unsigned.GetRealFee(minFee)
	require.NoError(t, err)

	tx := &types.Transaction{
		Execer:    []byte("coins"),
		Payload:   []byte("big-signature-payload"),
		Expire:    1700000000,
		Signature: &types.Signature{Ty: signID},
	}
	preSignFee, err := tx.GetRealFee(minFee)
	require.NoError(t, err)
	tx.Fee = preSignFee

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

func TestGetRealFeeWithPrefilledPubkey(t *testing.T) {
	registerBigSigDriver()
	const minFee = 100000
	for _, tc := range []struct {
		name    string
		payload int
		pubkey  int
		wantFee int64
	}{
		// 170 bytes of payload leaves less than one public key's worth of space before
		// the next fee bucket.
		{"exact", 170, testBigPubSize, 8 * minFee},
		// A prefilled key longer than reported must count in full, not be shrunk.
		{"longer", 180, testBigPubSize + 8, 9 * minFee},
		// A shorter or absent key must still be charged the reported length.
		{"shorter", 190, testBigPubSize - 22, 9 * minFee},
		{"absent", 190, 0, 9 * minFee},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &types.Transaction{Signature: &types.Signature{
				Ty: testBigSigCryptoID, Pubkey: make([]byte, tc.pubkey),
			}}
			tx.Payload = make([]byte, tc.payload)
			fee, err := tx.GetRealFee(minFee)
			require.NoError(t, err)
			require.Equal(t, tc.wantFee, fee)
		})
	}
}

func TestGetRealFeeKeepsLegacyBehaviourForUnsizedDriver(t *testing.T) {
	const minFee = 100000
	payload := bytes.Repeat([]byte("u"), 700)
	tx := &types.Transaction{Execer: []byte("coins"), Payload: payload, Fee: 1}

	want, err := tx.GetRealFee(minFee)
	require.NoError(t, err)
	hint := &types.Transaction{
		Execer:    []byte("coins"),
		Payload:   payload,
		Fee:       1,
		Signature: &types.Signature{Ty: types.EncodeSignID(testBigSigCryptoID+1, 2)},
	}
	got, err := hint.GetRealFee(minFee)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestGetRealFeeKeepsLegacyAllowanceForZeroSizeReporter(t *testing.T) {
	const minFee = 100000
	payload := bytes.Repeat([]byte("b"), 700)
	unsigned := &types.Transaction{Execer: []byte("coins"), Payload: payload}
	want, err := unsigned.GetRealFee(minFee)
	require.NoError(t, err)

	signID := types.EncodeSignID(int32(types.GetSignType("", "btcscript")), 2)
	sigLen, pubLen, ok := types.SignSizeHint("", signID)
	require.False(t, ok, "btcscript cannot report a fixed signature size")
	require.Zero(t, sigLen)
	require.Zero(t, pubLen)

	hinted := &types.Transaction{
		Execer:    []byte("coins"),
		Payload:   payload,
		Signature: &types.Signature{Ty: signID},
	}
	got, err := hinted.GetRealFee(minFee)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestSignSizeHintCoversBuiltInDriverOutput(t *testing.T) {
	for _, name := range []string{"secp256k1", "secp256k1eth", "ed25519", "sm2", "secp256r1"} {
		signID := types.EncodeSignID(int32(types.GetSignType("", name)), 2)
		sigLen, pubLen, ok := types.SignSizeHint("", signID)
		require.True(t, ok, name)

		cr, err := crypto.Load(name, -1)
		require.NoError(t, err, name)
		priv, err := cr.GenKey()
		require.NoError(t, err, name)
		require.LessOrEqual(t, len(priv.Sign([]byte("fee size check")).Bytes()), sigLen, name)
		require.LessOrEqual(t, len(priv.PubKey().Bytes()), pubLen, name)
	}
}

func TestGetRealFeeCountsFinalFeeAcrossBucketBoundary(t *testing.T) {
	registerBigSigDriver()

	const minFee = 100000
	signID := types.EncodeSignID(testBigSigCryptoID, 2)

	cr, err := crypto.Load(types.GetSignName("", int(signID)), -1)
	require.NoError(t, err)
	priv, err := cr.GenKey()
	require.NoError(t, err)

	// Sweep the payload through a 1000-byte fee boundary. The final Fee is itself part
	// of the signed transaction, so setting it after the estimate must not push the
	// transaction into the next fee bucket.
	for n := 0; n < 500; n++ {
		tx := &types.Transaction{
			Execer:    []byte("coins"),
			Payload:   bytes.Repeat([]byte("x"), n),
			Expire:    1700000000,
			Signature: &types.Signature{Ty: signID},
		}
		preSignFee, err := tx.GetRealFee(minFee)
		require.NoError(t, err)
		estimatedSize := types.Size(tx) + testBigSigSize + testBigPubSize + 32
		require.Equal(t, int64(estimatedSize/1000+1)*minFee, preSignFee, "payload length %d", n)
		tx.Fee = preSignFee
		tx.Sign(signID, priv)
		required, err := tx.GetRealFee(minFee)
		require.NoError(t, err)
		require.GreaterOrEqual(t, tx.GetFee(), required, "payload length %d", n)
		require.LessOrEqual(t, preSignFee-required, int64(minFee), "payload length %d", n)
	}
}

func TestTransactionsGetRealFeeCoversFinalMemberFees(t *testing.T) {
	registerBigSigDriver()

	// 105000 makes a 20-segment group cross the 3-byte protobuf varint boundary for Fee
	// while the initial 2-segment fee is still encoded in 3 bytes, so the head member
	// grows when the total increases. The size allowance must cover this growth.
	const minFee = 105000
	signID := types.EncodeSignID(testBigSigCryptoID, 2)

	for n := 0; n <= 3000; n++ {
		members := []*types.Transaction{
			{Execer: []byte("coins"), Payload: bytes.Repeat([]byte("g"), n)},
			{Execer: []byte("coins"), Payload: bytes.Repeat([]byte("g"), n)},
		}
		group, err := types.CreateTxGroup(members, minFee)
		require.NoError(t, err, "payload length %d", n)
		for _, member := range group.Txs {
			member.Signature = &types.Signature{Ty: signID}
		}
		total, err := group.GetRealFee(minFee)
		require.NoError(t, err, "payload length %d", n)

		group.Txs[0].Fee = total
		group.Txs[1].Fee = 0
		for _, member := range group.Txs {
			member.Signature = &types.Signature{
				Ty:        signID,
				Pubkey:    make([]byte, testBigPubSize),
				Signature: make([]byte, testBigSigSize),
			}
		}
		var required int64
		for _, member := range group.Txs {
			fee, err := member.GetRealFee(minFee)
			require.NoError(t, err)
			required += fee
		}
		require.GreaterOrEqual(t, total, required, "payload length %d", n)
	}
}

func TestTransactionsGetRealFeeUsesEachMemberSignatureType(t *testing.T) {
	registerBigSigDriver()

	const minFee = 100000
	bigSignID := types.EncodeSignID(testBigSigCryptoID, 2)
	smallSignID := types.EncodeSignID(types.SECP256K1, 2)
	newGroup := func(secondSignID int32) *types.Transactions {
		members := []*types.Transaction{
			{Execer: []byte("coins"), Payload: []byte("group-member-0")},
			{Execer: []byte("coins"), Payload: []byte("group-member-1")},
		}
		group, err := types.CreateTxGroup(members, minFee)
		require.NoError(t, err)
		group.Txs[0].Signature = &types.Signature{Ty: bigSignID}
		group.Txs[1].Signature = &types.Signature{Ty: secondSignID}
		return group
	}

	bigFee, err := newGroup(bigSignID).GetRealFee(minFee)
	require.NoError(t, err)
	smallFee, err := newGroup(smallSignID).GetRealFee(minFee)
	require.NoError(t, err)
	require.Greater(t, bigFee, smallFee,
		"each member must be estimated from its own signature type")
	group := newGroup(smallSignID)
	group.Txs[0].Fee = 20 * minFee
	total, err := group.GetRealFee(minFee)
	require.NoError(t, err)
	require.Equal(t, smallFee, total)
	require.Equal(t, int64(20*minFee), group.Txs[0].Fee)
}

func TestGetRealFeeRejectsOversizedReportedSignature(t *testing.T) {
	registerHugeSigDriver()

	tx := &types.Transaction{
		Execer:    []byte("coins"),
		Payload:   []byte("payload"),
		Signature: &types.Signature{Ty: types.EncodeSignID(testHugeSigCryptoID, 2)},
	}
	var err error
	// Check extreme sizes before adding the two reported lengths.
	require.NotPanics(t, func() {
		_, err = tx.GetRealFee(100000)
	})
	require.ErrorIs(t, err, types.ErrTxMsgSizeTooBig)
}

const testHugeSigCryptoID = 4004

var registerHugeSigOnce sync.Once

func registerHugeSigDriver() {
	registerHugeSigOnce.Do(func() {
		crypto.Register("testHugeSig", hugeSigCrypto{}, crypto.WithRegOptionTypeID(testHugeSigCryptoID))
	})
}

type hugeSigCrypto struct{ bigSigCrypto }

func (hugeSigCrypto) SignatureSize() int { return math.MaxInt - 1 }
