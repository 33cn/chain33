package wallet

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/crypto"
	qmocks "github.com/33cn/chain33/queue/mocks"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// newGroupFeeTestWallet builds the minimal wallet used by ProcSignRawTx. The
// mempool's recommended fee is supplied separately from the configured minimum.
func newGroupFeeTestWallet(t *testing.T, cfg *types.Chain33Config, properFee int64) (*Wallet, crypto.PrivKey) {
	t.Helper()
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
	cr, err := crypto.Load(types.GetSignName("", types.SECP256K1), 0)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)
	return wallet, key
}

// A single group member may only sign, not change the fee. The fee has to be
// checked against the node's admission rate (MinTxFeeRate), not the mempool's
// recommended rate, otherwise a valid group is rejected just because the
// recommendation is temporarily higher.
func TestProcSignRawTxSingleGroupMemberUsesMinFeeRate(t *testing.T) {
	const recommendedFee = int64(200000)
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	minFee := cfg.GetMinTxFeeRate()
	require.Equal(t, int64(100000), minFee)

	wallet, key := newGroupFeeTestWallet(t, cfg, recommendedFee)

	members := []*types.Transaction{
		{Execer: []byte("coins"), Payload: []byte("group-head"), ChainID: cfg.GetChainID()},
		{Execer: []byte("coins"), Payload: []byte("group-member"), ChainID: cfg.GetChainID()},
	}
	group, err := types.CreateTxGroup(members, minFee)
	require.NoError(t, err)
	// Two members, one fee unit each at the admission rate. This meets the
	// node's MinTxFeeRate check but is below the recommended 200000/unit.
	group.Txs[0].Fee = 2 * minFee
	group.RebuiltGroup()
	require.Equal(t, 2*minFee, group.Txs[0].Fee)

	signedHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(group.Tx())),
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "0",
		Index:   2,
	})
	require.NoError(t, err, "a group fee that meets MinTxFeeRate must not be rejected for being below the recommended fee")

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signedHead types.Transaction
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err := signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Len(t, signedGroup.Txs, 2)
	require.Equal(t, group.Txs[0].Fee, signedGroup.Txs[0].Fee, "single-member signing must not change the group fee")
	require.Equal(t, group.Txs[0].Header, signedGroup.Txs[0].Header, "single-member signing must not change the member header")
	require.Equal(t, group.Txs[1].Header, signedGroup.Txs[1].Header)
	require.NotEmpty(t, signedGroup.Txs[1].GetSignature().GetSignature())
	require.NoError(t, signedGroup.Check(cfg, 0, minFee, 0))
}

// The sign-type hint reserves an extra 32 bytes and uses the driver's maximum
// DER size. A real ECDSA signature can be smaller and land in a lower fee tier,
// so a group that already pays its actual signed size must not be rejected by
// the conservative estimate.
func TestProcSignRawTxSingleGroupMemberUsesActualSignatureSize(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	minFee := cfg.GetMinTxFeeRate()
	wallet, key := newGroupFeeTestWallet(t, cfg, minFee)
	signID := types.EncodeSignID(types.SECP256K1, 0)

	members := []*types.Transaction{
		{Execer: []byte("coins"), Payload: []byte("head"), ChainID: cfg.GetChainID()},
		{Execer: []byte("coins"), Payload: bytes.Repeat([]byte("p"), 820), ChainID: cfg.GetChainID()},
	}
	group, err := types.CreateTxGroup(members, minFee)
	require.NoError(t, err)
	// Fund the group at the actual signed size: one fee unit per member. The
	// hint-based estimate would charge the large member two units.
	group.Txs[0].Fee = 2 * minFee
	group.RebuiltGroup()

	hint := group.Txs[1].Clone()
	hint.Signature = &types.Signature{Ty: signID}
	hintGroup := &types.Transactions{Txs: []*types.Transaction{group.Txs[0], hint}}
	hintFee, err := hintGroup.GetRealFee(minFee)
	require.NoError(t, err)
	require.Equal(t, 3*minFee, hintFee, "the size hint must land in the higher fee tier")

	actual := group.Txs[1].Clone()
	require.NoError(t, actual.SignTx(signID, key))
	require.Less(t, actual.Size(), 1000, "the real ECDSA-signed member must stay in the lower fee tier")
	actualGroup := &types.Transactions{Txs: []*types.Transaction{group.Txs[0], actual}}
	actualFee, err := actualGroup.GetRealFee(minFee)
	require.NoError(t, err)
	require.Equal(t, 2*minFee, actualFee, "the group fee must cover the actual signed size")
	require.Less(t, actualFee, hintFee)

	signedHex, err := wallet.ProcSignRawTx(&types.ReqSignRawTx{
		TxHex:   hex.EncodeToString(types.Encode(group.Tx())),
		Privkey: hex.EncodeToString(key.Bytes()),
		Expire:  "0",
		Index:   2,
	})
	require.NoError(t, err, "a group fee that covers the actual signature size must not be rejected by the estimated size")

	raw, err := common.FromHex(signedHex)
	require.NoError(t, err)
	var signedHead types.Transaction
	require.NoError(t, types.Decode(raw, &signedHead))
	signedGroup, err := signedHead.GetTxGroup()
	require.NoError(t, err)
	require.Len(t, signedGroup.Txs, 2)
	require.Equal(t, group.Txs[0].Fee, signedGroup.Txs[0].Fee, "single-member signing must not change the group fee")
	require.Equal(t, group.Txs[0].Header, signedGroup.Txs[0].Header, "single-member signing must not change the member header")
	require.NotEmpty(t, signedGroup.Txs[1].GetSignature().GetSignature())
	require.NoError(t, signedGroup.Check(cfg, 0, minFee, 0))
}
