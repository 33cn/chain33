package wallet

import (
	"bytes"
	"encoding/hex"
	"sync"
	"testing"

	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/crypto"
	qmocks "github.com/33cn/chain33/queue/mocks"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// feeTestCryptoID is a manual type id outside the range used by the built-in drivers.
const feeTestCryptoID = 4003

const (
	feeTestSigSize = 7740
	feeTestPubSize = 32
)

var registerFeeTestOnce sync.Once

// feeTestCrypto is a deterministic stand-in for a driver with a large fixed-size
// signature, such as a hash-based post-quantum scheme. The wallet has to charge for that
// signature before it signs, otherwise the mempool rejects the signed transaction.
type feeTestCrypto struct{}

func (feeTestCrypto) GenKey() (crypto.PrivKey, error) {
	seed := common.Sha256([]byte("wallet-fee-test-key"))
	return feeTestPriv{seed: seed}, nil
}

func (feeTestCrypto) SignatureFromBytes(b []byte) (crypto.Signature, error) {
	return feeTestSig(b), nil
}

func (feeTestCrypto) PrivKeyFromBytes(b []byte) (crypto.PrivKey, error) {
	return feeTestPriv{seed: b}, nil
}

func (feeTestCrypto) PubKeyFromBytes(b []byte) (crypto.PubKey, error) { return feeTestPub(b), nil }

func (feeTestCrypto) Validate(msg, pub, sig []byte) error {
	if len(pub) != feeTestPubSize || len(sig) != feeTestSigSize {
		return crypto.ErrSign
	}
	if !bytes.Equal(sig[:common.Sha256Len], common.Sha256(msg)) {
		return crypto.ErrSign
	}
	return nil
}

// SignatureSize and PubkeySize implement crypto.SignSizeReporter.
func (feeTestCrypto) SignatureSize() int { return feeTestSigSize }

func (feeTestCrypto) PubkeySize() int { return feeTestPubSize }

type feeTestPriv struct{ seed []byte }

func (p feeTestPriv) Bytes() []byte { return p.seed }

func (p feeTestPriv) PubKey() crypto.PubKey { return feeTestPub(common.Sha256(p.seed)) }

func (p feeTestPriv) Sign(msg []byte) crypto.Signature {
	sig := make([]byte, feeTestSigSize)
	copy(sig, common.Sha256(msg))
	return feeTestSig(sig)
}

func (p feeTestPriv) Equals(other crypto.PrivKey) bool { return bytes.Equal(p.Bytes(), other.Bytes()) }

type feeTestPub []byte

func (p feeTestPub) Bytes() []byte { return p }

func (p feeTestPub) KeyString() string { return string(p) }

func (p feeTestPub) VerifyBytes(msg []byte, sig crypto.Signature) bool {
	return feeTestCrypto{}.Validate(msg, p, sig.Bytes()) == nil
}

func (p feeTestPub) Equals(other crypto.PubKey) bool { return bytes.Equal(p, other.Bytes()) }

type feeTestSig []byte

func (s feeTestSig) Bytes() []byte { return s }

func (s feeTestSig) IsZero() bool { return len(s) == 0 }

func (s feeTestSig) String() string { return string(s) }

func (s feeTestSig) Equals(other crypto.Signature) bool { return bytes.Equal(s, other.Bytes()) }

func registerFeeTestDriver() {
	registerFeeTestOnce.Do(func() {
		crypto.Register("testBigSigWallet", feeTestCrypto{}, crypto.WithRegOptionTypeID(feeTestCryptoID))
	})
}

// TestProcSignRawTxChargesForTheSignatureItWillProduce signs an unsigned transaction with
// a driver whose signature is far larger than the fixed allowance GetRealFee adds. The
// fee has to be fixed before signing (it is covered by the signature), so it must be
// estimated from the driver's reported size; otherwise the signed transaction is below
// the mempool's own minimum fee and is rejected.
func TestProcSignRawTxChargesForTheSignatureItWillProduce(t *testing.T) {
	registerFeeTestDriver()

	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)

	wallet := &Wallet{
		client:     qm,
		api:        api,
		SignType:   feeTestCryptoID,
		lastHeader: &types.Header{},
	}
	cr, err := crypto.Load(types.GetSignName("", wallet.SignType), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)

	unsignedTx := &types.Transaction{Execer: []byte("coins"), Payload: []byte("wallet-fee-payload")}
	unsigned := &types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(unsignedTx)),
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "0",
	}

	signedHex, err := wallet.ProcSignRawTx(unsigned)
	require.NoError(t, err)

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signed types.Transaction
	require.NoError(t, types.Decode(raw, &signed))
	require.Len(t, signed.GetSignature().GetSignature(), feeTestSigSize, "the large-signature driver must be the one that signed")

	requiredFee, err := signed.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, signed.GetFee(), requiredFee,
		"the fee fixed before signing must cover the transaction as submitted")
}
