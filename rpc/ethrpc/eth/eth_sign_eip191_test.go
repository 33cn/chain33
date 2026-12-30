package eth

// Regression tests for eth_sign: the input must be treated as a message and
// hashed with the EIP-191 personal-message prefix before signing. The old code
// signed the caller-supplied 32 bytes directly as a digest, which let anyone
// have the node wallet sign an arbitrary transaction hash and then submit it.

import (
	"crypto/ecdsa"
	"math/big"
	"testing"

	clientMocks "github.com/33cn/chain33/client/mocks"
	ctypes "github.com/33cn/chain33/types"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	etypes "github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newEthHandlerForSign(t *testing.T, priv *ecdsa.PrivateKey, address string) *ethHandler {
	t.Helper()
	mockAPI := &clientMocks.QueueProtocolAPI{}
	mockAPI.On("ExecWalletFunc", "wallet", "DumpPrivkey", &ctypes.ReqString{Data: address}).
		Return(&ctypes.ReplyString{Data: hexutil.Encode(ethcrypto.FromECDSA(priv))}, nil)
	// The signing path is gated behind an explicit opt-in; these tests exercise
	// the enabled path.
	h := &ethHandler{enableSign: true}
	h.cli.Init(q.Client(), mockAPI)
	return h
}

// recoverSigner recovers the signer address for a given digest and 65-byte
// signature, failing the test when recovery itself errors.
func recoverSigner(t *testing.T, digest, sig []byte) common.Address {
	t.Helper()
	// crypto.Ecrecover expects V=0/1; the RPC returns geth's 27/28 encoding.
	recoverSig := append([]byte(nil), sig...)
	if recoverSig[64] >= 27 {
		recoverSig[64] -= 27
	}
	pub, err := ethcrypto.Ecrecover(digest, recoverSig)
	require.NoError(t, err)
	pubKey, err := ethcrypto.UnmarshalPubkey(pub)
	require.NoError(t, err)
	return ethcrypto.PubkeyToAddress(*pubKey)
}

func TestEthHandler_SignUsesEIP191Prefix(t *testing.T) {
	priv, err := ethcrypto.GenerateKey()
	require.NoError(t, err)
	addr := ethcrypto.PubkeyToAddress(priv.PublicKey)
	h := newEthHandlerForSign(t, priv, addr.Hex())

	// Exactly 32 bytes: under the old semantics these bytes were signed as the
	// digest directly, so this is the input shape an attacker would use.
	msgBytes := []byte("0123456789abcdef0123456789abcdef")
	require.Len(t, msgBytes, 32)
	msg := hexutil.Bytes(msgBytes)

	sigHex, err := h.Sign(addr.Hex(), &msg)
	require.NoError(t, err)
	sig, err := hexutil.Decode(sigHex)
	require.NoError(t, err)
	require.Len(t, sig, 65, "must keep the R||S||V compact format")

	// Use geth's helper as an independent oracle for the EIP-191 digest
	// instead of repeating the implementation's prefix formatting.
	digest := accounts.TextHash(msgBytes)
	assert.Contains(t, []byte{27, 28}, sig[64], "V must use geth's 27/28 encoding")
	assert.Equal(t, addr, recoverSigner(t, digest, sig),
		"signature must correspond to the EIP-191 prefixed digest")

	// It must not correspond to the raw 32-byte input (the old, dangerous input).
	assert.NotEqual(t, addr, recoverSigner(t, msgBytes, sig),
		"signature must not correspond to the raw digest")
}

func TestEthHandler_SignCannotBeReusedAsTransactionSignature(t *testing.T) {
	priv, err := ethcrypto.GenerateKey()
	require.NoError(t, err)
	addr := ethcrypto.PubkeyToAddress(priv.PublicKey)
	h := newEthHandlerForSign(t, priv, addr.Hex())

	// Build a real legacy transaction and its EIP-155 signing hash, i.e. the
	// exact digest the attacker would previously ask eth_sign to sign.
	to := common.HexToAddress("0x0000000000000000000000000000000000000001")
	tx := etypes.NewTx(&etypes.LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(1),
		Gas:      21000,
		To:       &to,
		Value:    big.NewInt(0),
	})
	txHash := etypes.NewEIP155Signer(big.NewInt(3999)).Hash(tx)

	msg := hexutil.Bytes(txHash.Bytes())
	sigHex, err := h.Sign(addr.Hex(), &msg)
	require.NoError(t, err)
	sig, err := hexutil.Decode(sigHex)
	require.NoError(t, err)
	require.Len(t, sig, 65)
	assert.Contains(t, []byte{27, 28}, sig[64], "V must use geth's 27/28 encoding")

	// The check eth_sendRawTransaction performs over the tx hash must reject it.
	pubBytes := ethcrypto.FromECDSAPub(&priv.PublicKey)
	assert.False(t, ethcrypto.VerifySignature(pubBytes, txHash.Bytes(), sig[:64]),
		"eth_sign output must not verify as a transaction signature over the tx hash")

	// Recovering over the tx hash must not yield the wallet address.
	assert.NotEqual(t, addr, recoverSigner(t, txHash.Bytes(), sig),
		"signature must not recover to the wallet address over the raw tx hash")

	// It does verify against the EIP-191 prefixed hash of the same bytes, which
	// confirms the byte string was signed as a message, not as a digest.
	prefixedDigest := accounts.TextHash(txHash.Bytes())
	assert.Equal(t, addr, recoverSigner(t, prefixedDigest, sig))
}

func TestEthHandler_SignDisabledByDefault(t *testing.T) {
	priv, err := ethcrypto.GenerateKey()
	require.NoError(t, err)
	addr := ethcrypto.PubkeyToAddress(priv.PublicKey)

	mockAPI := &clientMocks.QueueProtocolAPI{}
	// Register the expectation so we can assert it is never invoked.
	mockAPI.On("ExecWalletFunc", "wallet", "DumpPrivkey", mock.Anything).
		Return(&ctypes.ReplyString{Data: hexutil.Encode(ethcrypto.FromECDSA(priv))}, nil)

	// Zero value models a config with no enableEthSign key: secure default.
	h := &ethHandler{}
	h.cli.Init(q.Client(), mockAPI)

	msg := hexutil.Bytes([]byte("0123456789abcdef0123456789abcdef"))
	_, err = h.Sign(addr.Hex(), &msg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled")
	assert.Contains(t, err.Error(), "enableEthSign=true")

	mockAPI.AssertNotCalled(t, "ExecWalletFunc", "wallet", "DumpPrivkey", mock.Anything)
}

func TestEthSignEnabledFromConfig(t *testing.T) {
	// Default configuration (key false/absent) keeps eth_sign disabled.
	defaultCfg := ctypes.NewChain33Config(ctypes.GetDefaultCfgstring())
	assert.False(t, ethSignEnabledFromConfig(defaultCfg), "default config must keep eth_sign disabled")

	// The key must be true to enable signing.
	cfg := ctypes.NewChain33Config(ctypes.GetDefaultCfgstring())
	cfg.GetSubConfig().RPC["eth"] = []byte(`{"enableEthSign":true}`)
	assert.True(t, ethSignEnabledFromConfig(cfg))

	// An absent key must not enable signing.
	cfg.GetSubConfig().RPC["eth"] = []byte(`{}`)
	assert.False(t, ethSignEnabledFromConfig(cfg))
}

func TestEthHandler_SignNilMessage(t *testing.T) {
	priv, err := ethcrypto.GenerateKey()
	require.NoError(t, err)
	addr := ethcrypto.PubkeyToAddress(priv.PublicKey)
	h := newEthHandlerForSign(t, priv, addr.Hex())

	_, err = h.Sign(addr.Hex(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "message")

	mockAPI := h.cli.QueueProtocolAPI.(*clientMocks.QueueProtocolAPI)
	mockAPI.AssertNotCalled(t, "ExecWalletFunc", "wallet", "DumpPrivkey", mock.Anything)
}
