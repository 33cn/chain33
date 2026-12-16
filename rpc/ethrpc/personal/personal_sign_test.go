package personal

import (
	"crypto/ecdsa"
	"testing"

	clientMocks "github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/queue"
	ctypes "github.com/33cn/chain33/types"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPersonalHandlerForSign(t *testing.T, priv *ecdsa.PrivateKey, address string) (*personalHandler, *clientMocks.QueueProtocolAPI) {
	t.Helper()
	mockAPI := &clientMocks.QueueProtocolAPI{}
	mockAPI.On("ExecWalletFunc", "wallet", "DumpPrivkey", &ctypes.ReqString{Data: address}).
		Return(&ctypes.ReplyString{Data: hexutil.Encode(ethcrypto.FromECDSA(priv))}, nil)
	ql := queue.New("test-personal-sign")
	cfg := ctypes.NewChain33Config(ctypes.GetDefaultCfgstring())
	ql.SetConfig(cfg)
	h := &personalHandler{cfg: cfg}
	h.cli.Init(ql.Client(), mockAPI)
	return h, mockAPI
}

func TestPersonalHandler_SignUsesEIP191Prefix(t *testing.T) {
	priv, err := ethcrypto.GenerateKey()
	require.NoError(t, err)
	addr := ethcrypto.PubkeyToAddress(priv.PublicKey)
	h, mockAPI := newPersonalHandlerForSign(t, priv, addr.Hex())

	msgBytes := []byte{0x01, 0x02, 0xff}
	msg := hexutil.Bytes(msgBytes)

	sigHex, err := h.Sign(&msg, addr.Hex(), "")
	require.NoError(t, err)
	sig, err := hexutil.Decode("0x" + sigHex)
	require.NoError(t, err)
	require.Len(t, sig, 65)

	digest := accounts.TextHash(msgBytes)
	assert.Equal(t, addr, recoverPersonalSigner(t, digest, sig),
		"signature must correspond to the standard EIP-191 digest")
	mockAPI.AssertCalled(t, "ExecWalletFunc", "wallet", "DumpPrivkey", &ctypes.ReqString{Data: addr.Hex()})
}

func recoverPersonalSigner(t *testing.T, digest, sig []byte) common.Address {
	t.Helper()
	pub, err := ethcrypto.Ecrecover(digest, sig)
	require.NoError(t, err)
	pubKey, err := ethcrypto.UnmarshalPubkey(pub)
	require.NoError(t, err)
	return ethcrypto.PubkeyToAddress(*pubKey)
}
