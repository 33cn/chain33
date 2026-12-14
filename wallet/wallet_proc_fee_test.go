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
	cty "github.com/33cn/chain33/system/dapp/coins/types"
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
		Expire:  "120s",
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

func TestSendToAddressChargesForTheSignatureItWillProduce(t *testing.T) {
	registerFeeTestDriver()

	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)
	var sent *types.Transaction
	api.On("SendTx", mock.Anything).Run(func(args mock.Arguments) {
		sent = args.Get(0).(*types.Transaction)
	}).Return(&types.Reply{IsOk: true}, nil)

	wallet := &Wallet{
		client:   qm,
		api:      api,
		SignType: feeTestCryptoID,
	}
	cr, err := crypto.Load(types.GetSignName("", wallet.SignType), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)

	_, err = wallet.SendToAddress(key, 0, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu", 1000, "fee-test", false, "")
	require.NoError(t, err)
	require.NotNil(t, sent)
	require.Len(t, sent.GetSignature().GetSignature(), feeTestSigSize, "the large-signature driver must be the one that signed")

	requiredFee, err := sent.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, sent.GetFee(), requiredFee)
}

func TestProcSignRawTxChargesForEveryGroupMember(t *testing.T) {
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

	members := []*types.Transaction{
		{Execer: []byte("coins"), Payload: []byte("group-member-0"), ChainID: cfg.GetChainID()},
		{Execer: []byte("coins"), Payload: []byte("group-member-1"), ChainID: cfg.GetChainID()},
	}
	group, err := types.CreateTxGroup(members, properFee)
	require.NoError(t, err)
	head := group.Tx()
	unsigned := &types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(head)),
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "120s",
		Index:   0,
	}

	signedHex, err := wallet.ProcSignRawTx(unsigned)
	require.NoError(t, err)

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signedHead types.Transaction
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err := signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Len(t, signedGroup.Txs, 2)

	var totalRequired int64
	for _, member := range signedGroup.Txs {
		require.Len(t, member.GetSignature().GetSignature(), feeTestSigSize)
		required, err := member.GetRealFee(properFee)
		require.NoError(t, err)
		totalRequired += required
	}
	require.Zero(t, signedGroup.Txs[1].GetFee())
	require.GreaterOrEqual(t, signedGroup.Txs[0].GetFee(), totalRequired,
		"the group fee must be charged for every member's signature")
	require.NoError(t, signedGroup.Check(cfg, 0, properFee, 0))
}

func TestNewMergeBalanceTxChargesForTheSignatureItWillProduce(t *testing.T) {
	registerFeeTestDriver()

	const (
		balance   = int64(10000000)
		properFee = int64(100000)
		signID    = feeTestCryptoID
	)
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())

	tx, err := newMergeBalanceTx(cfg, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu", "merge", balance, 100000, types.EncodeSignID(signID, 0), properFee, 1)
	require.NoError(t, err)
	require.NotNil(t, tx)

	var action cty.CoinsAction
	require.NoError(t, types.Decode(tx.Payload, &action))
	require.Equal(t, balance-tx.GetFee(), action.GetTransfer().GetAmount())

	cr, err := crypto.Load(types.GetSignName("", signID), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)
	tx.Sign(types.EncodeSignID(signID, 0), key)
	require.Len(t, tx.GetSignature().GetSignature(), feeTestSigSize)
	requiredFee, err := tx.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, tx.GetFee(), requiredFee)
}
