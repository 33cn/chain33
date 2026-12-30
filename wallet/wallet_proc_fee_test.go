package wallet

import (
	"bytes"
	"encoding/hex"
	"math/rand"
	"sync"
	"testing"

	"github.com/33cn/chain33/account"
	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	dbm "github.com/33cn/chain33/common/db"
	"github.com/33cn/chain33/queue"
	qmocks "github.com/33cn/chain33/queue/mocks"
	"github.com/33cn/chain33/system/address/eth"
	cty "github.com/33cn/chain33/system/dapp/coins/types"
	"github.com/33cn/chain33/types"
	wcom "github.com/33cn/chain33/wallet/common"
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

func TestProcSignRawTxChargesForTheSignatureInsteadOfAStaleOne(t *testing.T) {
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

	signID := types.EncodeSignID(feeTestCryptoID, 0)
	unsignedTx := &types.Transaction{
		Execer:  []byte("coins"),
		Payload: []byte("wallet-stale-signature"),
		// ProcSignRawTx will replace this tiny signature with the requested signer.
		Signature: &types.Signature{Ty: signID, Pubkey: []byte{1}, Signature: []byte{1}},
	}
	signedHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(unsignedTx)),
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "120s",
	})
	require.NoError(t, err)

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signed types.Transaction
	require.NoError(t, types.Decode(raw, &signed))
	require.Len(t, signed.GetSignature().GetSignature(), feeTestSigSize)
	requiredFee, err := signed.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, signed.GetFee(), requiredFee)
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

	group.Txs[0].Fee = 30 * properFee
	group.RebuiltGroup()
	unsigned.TxHex = hex.EncodeToString(types.Encode(group.Tx()))
	signedHex, err = wallet.ProcSignRawTx(unsigned)
	require.NoError(t, err)
	raw, err = common.FromHex(signedHex)
	require.NoError(t, err)
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err = signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Equal(t, group.Txs[0].Fee, signedGroup.Txs[0].Fee)
}

// TestProcSignRawTxRejectsUnderfundedMixedGroupMember signs one member of a mixed
// ECDSA/PQ group at a time. The group fee fixed when the group was created only
// reserves 300 bytes per member, so it is too low for a 7,740-byte PQ signature at
// index > 0. The wallet must reject that signing request instead of returning a
// transaction that fails the node's group fee check; it must not silently raise the
// fee either because that changes the header already signed by other members.
func TestProcSignRawTxRejectsUnderfundedMixedGroupMember(t *testing.T) {
	const properFee = int64(100000)
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)

	wallet := &Wallet{
		client:     qm,
		api:        api,
		SignType:   types.SECP256K1,
		lastHeader: &types.Header{},
	}
	ecdsaDriver, err := crypto.Load(types.GetSignName("", types.SECP256K1), 0)
	require.NoError(t, err)
	ecdsaKey, err := ecdsaDriver.GenKey()
	require.NoError(t, err)
	pqKey := pqTestKey(t)

	members := []*types.Transaction{
		{Execer: []byte("coins"), Payload: []byte("mixed-group-head"), ChainID: cfg.GetChainID()},
		{Execer: []byte("coins"), Payload: []byte("mixed-group-pq-member"), ChainID: cfg.GetChainID()},
	}
	group, err := types.CreateTxGroup(members, properFee)
	require.NoError(t, err)
	unsigned := &types.ReqSignRawTx{
		TxHex:     hex.EncodeToString(types.Encode(group.Tx())),
		Privkey:   hex.EncodeToString(pqKey.Bytes()),
		AddressID: types.PQAddressID,
		Expire:    "0",
		Index:     2,
	}

	// The creation fee did not account for a PQ signature: reject before signing.
	_, err = wallet.ProcSignRawTx(unsigned)
	require.ErrorIs(t, err, types.ErrTxFeeTooLow)

	// Once the group fee covers the PQ signature, signing the member succeeds without
	// changing the already-created header or fee; then the ECDSA head can sign too.
	group.Txs[0].Fee = 30 * properFee
	group.RebuiltGroup()
	unsigned.TxHex = hex.EncodeToString(types.Encode(group.Tx()))
	signedHex, err := wallet.ProcSignRawTx(unsigned)
	require.NoError(t, err)

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signedHead types.Transaction
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err := signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Equal(t, group.Txs[0].Fee, signedGroup.Txs[0].Fee)
	require.Equal(t, group.Txs[0].Header, signedGroup.Txs[0].Header)
	require.Equal(t, types.EncodeSignID(types.PQCryptoID, types.PQAddressID), signedGroup.Txs[1].GetSignature().GetTy())

	signedHex, err = wallet.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   signedHex,
		Privkey: hex.EncodeToString(ecdsaKey.Bytes()),
		Expire:  "0",
		Index:   1,
	})
	require.NoError(t, err)
	raw, err = common.FromHex(signedHex)
	require.NoError(t, err)
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err = signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Equal(t, types.EncodeSignID(types.SECP256K1, 0), signedGroup.Txs[0].GetSignature().GetTy())
	require.NoError(t, signedGroup.Check(cfg, 0, properFee, 0))
	require.True(t, signedGroup.CheckSign(0))
}

func TestProcSignRawTxSigningHeadPreservesSignedMember(t *testing.T) {
	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)

	wallet := &Wallet{
		client:     qm,
		api:        api,
		SignType:   types.SECP256K1,
		lastHeader: &types.Header{},
	}
	cr, err := crypto.Load(types.GetSignName("", wallet.SignType), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)

	members := []*types.Transaction{
		{Execer: []byte("coins"), Payload: []byte("group-head-index-one"), ChainID: cfg.GetChainID()},
		{Execer: []byte("coins"), Payload: []byte("group-member-index-one"), ChainID: cfg.GetChainID()},
	}
	group, err := types.CreateTxGroup(members, properFee)
	require.NoError(t, err)
	memberKey, err := cr.GenKey()
	require.NoError(t, err)
	memberHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(group.Tx())),
		Privkey: hex.EncodeToString(memberKey.Bytes()),
		Expire:  "0",
		Index:   2,
	})
	require.NoError(t, err)
	signedHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   memberHex,
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "120s",
		Index:   1,
	})
	require.NoError(t, err)

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signedHead types.Transaction
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err := signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Len(t, signedGroup.Txs, 2)
	require.Equal(t, group.Txs[0].Fee, signedGroup.Txs[0].Fee)
	require.Equal(t, group.Txs[0].Expire, signedGroup.Txs[0].Expire)
	require.Equal(t, group.Txs[1].Header, signedGroup.Txs[1].Header)
	require.Equal(t, memberKey.PubKey().Bytes(), signedGroup.Txs[1].Signature.Pubkey)
	require.True(t, signedGroup.CheckSign(0))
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

func TestNewMergeBalanceTxDynamicFeeBoundary(t *testing.T) {
	registerFeeTestDriver()
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	const rate int64 = 100000
	// The large signature raises the initial one-segment fee to eight segments.
	const fee = 8 * rate
	for _, balance := range []int64{fee - 1, fee, fee + 1} {
		tx, err := newMergeBalanceTx(cfg, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu", "merge", balance, rate, types.EncodeSignID(feeTestCryptoID, 0), rate, 1)
		require.NoError(t, err)
		if balance <= fee {
			require.Nil(t, tx, "balance %d", balance)
			continue
		}
		require.NotNil(t, tx)
		require.Equal(t, fee, tx.Fee)
		var action cty.CoinsAction
		require.NoError(t, types.Decode(tx.Payload, &action))
		require.Equal(t, int64(1), action.GetTransfer().GetAmount())
	}
}

func TestProcSignRawTxChargesAcrossExpireBoundary(t *testing.T) {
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

	for n := 0; n <= 400; n++ {
		unsignedTx := &types.Transaction{
			Execer:  []byte("coins"),
			Payload: bytes.Repeat([]byte("p"), n),
		}
		signedHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
			TxHex:   hex.EncodeToString(types.Encode(unsignedTx)),
			Privkey: hex.EncodeToString(key.Bytes()),
			Expire:  "120s",
		})
		require.NoError(t, err, "payload length %d", n)
		raw, err := common.FromHex(signedHex)
		require.NoError(t, err)
		var signed types.Transaction
		require.NoError(t, types.Decode(raw, &signed))
		required, err := signed.GetRealFee(properFee)
		require.NoError(t, err)
		require.GreaterOrEqual(t, signed.GetFee(), required, "payload length %d", n)
	}
}

func TestSendTransactionChargesAcrossExpireBoundary(t *testing.T) {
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

	for n := 0; n <= 400; n++ {
		sent = nil
		payload := &types.ReqString{Data: string(bytes.Repeat([]byte("s"), n))}
		_, err := wallet.sendTransaction(payload, []byte("coins"), key, 0, "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu")
		require.NoError(t, err, "payload length %d", n)
		require.NotNil(t, sent)
		required, err := sent.GetRealFee(properFee)
		require.NoError(t, err)
		require.GreaterOrEqual(t, sent.GetFee(), required, "payload length %d", n)
	}

	wallet.minFee = 10 * properFee
	_, err = wallet.sendTransaction(&types.ReqString{Data: "short"}, []byte("coins"), key, 0, "")
	require.NoError(t, err)
	require.Equal(t, wallet.minFee, sent.Fee)
}

func TestCreateSendToAddressChargesAcrossExpireBoundary(t *testing.T) {
	registerFeeTestDriver()

	const properFee = 100000
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)

	wallet := &Wallet{
		client: qm,
		api:    api,
	}
	signID := types.EncodeSignID(feeTestCryptoID, 0)
	cr, err := crypto.Load(types.GetSignName("", feeTestCryptoID), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)

	for n := 0; n <= 400; n++ {
		tx, err := wallet.createSendToAddress(
			"1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu", 1000, string(bytes.Repeat([]byte("n"), n)),
			false, "", signID,
		)
		require.NoError(t, err, "payload length %d", n)
		tx.Sign(signID, key)
		signedRequired, err := tx.GetRealFee(properFee)
		require.NoError(t, err)
		require.GreaterOrEqual(t, tx.GetFee(), signedRequired, "payload length %d", n)
	}
}

func TestProcMergeBalanceSignsWithAddressType(t *testing.T) {
	registerFeeTestDriver()

	const (
		balance   = int64(10000000)
		properFee = int64(100000)
	)
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	qm := &qmocks.Client{}
	qm.On("GetConfig").Return(cfg)
	api := &mocks.QueueProtocolAPI{}
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: properFee}, nil)
	api.On("GetLastHeader").Return(&types.Header{StateHash: []byte("state")}, nil)

	cr, err := crypto.Load(types.GetSignName("", feeTestCryptoID), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)
	addr := address.PubKeyToAddr(eth.ID, key.PubKey().Bytes())
	accountValue := types.Encode(&types.Account{Addr: addr, Balance: balance})
	api.On("StoreGet", mock.Anything).Return(&types.StoreReplyValue{Values: [][]byte{accountValue}}, nil)

	db, err := dbm.NewGoMemDB("wallet-fee-test", "", 0)
	require.NoError(t, err)
	ws := newStore(db)
	require.NoError(t, ws.Set(wcom.CalcWalletSeed(), []byte("seed")))
	encrypted := wcom.CBCEncrypterPrivkey([]byte("password"), key.Bytes())
	require.NoError(t, ws.SetWalletAccount(false, addr, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    addr,
		Label:   "account:000",
	}))

	var sent *types.Transaction
	qm.On("NewMessage", "mempool", int64(types.EventTx), mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*types.Transaction) }).
		Return(&queue.Message{})
	qm.On("Send", mock.Anything, true).Return(nil)
	qm.On("Wait", mock.Anything).Return(&queue.Message{Data: &types.Reply{IsOk: true}}, nil)

	wallet := &Wallet{
		client:      qm,
		api:         api,
		Password:    "password",
		SignType:    feeTestCryptoID,
		FeeAmount:   properFee,
		walletStore: ws,
		accountdb:   account.NewCoinsAccount(cfg),
		random:      rand.New(rand.NewSource(1)),
		lastHeader:  &types.Header{},
	}

	reply, err := wallet.ProcMergeBalance(&types.ReqWalletMergeBalance{To: "1L1zEgVcjqdM2KkQixENd7SZTaudKkcyDu"})
	require.NoError(t, err)
	require.NotNil(t, reply)
	require.Len(t, reply.Hashes, 1)
	require.NotNil(t, sent)
	require.Equal(t, types.EncodeSignID(feeTestCryptoID, eth.ID), sent.GetSignature().GetTy())
	require.Len(t, sent.GetSignature().GetSignature(), feeTestSigSize)
	required, err := sent.GetRealFee(properFee)
	require.NoError(t, err)
	require.GreaterOrEqual(t, sent.GetFee(), required)
}
