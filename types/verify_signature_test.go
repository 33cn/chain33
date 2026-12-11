package types_test

import (
	"errors"
	"testing"

	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system/address"
	_ "github.com/33cn/chain33/system/crypto/init"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

// testSignTyCryptoID is a manual type id outside the range used by the built-in drivers.
const testSignTyCryptoID = 4000

// signTyBinderCrypto is a driver that only accepts one canonical signature type. It
// stands in for the post-quantum driver, whose signature type must not be relabeled
// with another address id.
type signTyBinderCrypto struct{}

func (signTyBinderCrypto) GenKey() (crypto.PrivKey, error) { return nil, errors.New("unsupported") }

func (signTyBinderCrypto) SignatureFromBytes([]byte) (crypto.Signature, error) {
	return nil, errors.New("unsupported")
}

func (signTyBinderCrypto) PrivKeyFromBytes([]byte) (crypto.PrivKey, error) {
	return nil, errors.New("unsupported")
}

func (signTyBinderCrypto) PubKeyFromBytes([]byte) (crypto.PubKey, error) {
	return nil, errors.New("unsupported")
}

func (signTyBinderCrypto) Validate(_, _, _ []byte) error { return nil }

func (signTyBinderCrypto) ValidSignTy(ty int32) bool {
	return ty == types.EncodeSignID(testSignTyCryptoID, 5)
}

func TestCheckSignHonorsSignTyBinder(t *testing.T) {
	crypto.Register("testSignTyBinder", signTyBinderCrypto{}, crypto.WithRegOptionTypeID(testSignTyCryptoID))

	canonical := &types.Signature{Ty: types.EncodeSignID(testSignTyCryptoID, 5)}
	require.True(t, types.CheckSign([]byte("msg"), "", canonical, 1))

	relabeled := &types.Signature{Ty: types.EncodeSignID(testSignTyCryptoID, 4)}
	require.False(t, types.CheckSign([]byte("msg"), "", relabeled, 1))
}

func TestVerifySignatureChecksSignAddressAfterFork(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	cr, err := crypto.Load("secp256k1", -1)
	require.NoError(t, err)
	priv, err := cr.GenKey()
	require.NoError(t, err)

	// Address id 3 is the UTXO outpoint driver: it cannot derive an account address,
	// so From() would panic on it. The signature itself is valid.
	tx := &types.Transaction{Payload: []byte("sign-address-fork")}
	tx.Sign(types.EncodeSignID(types.SECP256K1, 3), priv)

	block := &types.Block{Height: 1, Txs: []*types.Transaction{tx}}
	// The local default config enables every fork at height 0, so pin this fork closed
	// for the "before" case and then open it to prove the rule is gated by the fork.
	cfg.SetFork("ForkCheckSignAddress", types.MaxHeight)
	require.True(t, types.VerifySignature(cfg, block, block.Txs))

	cfg.SetFork("ForkCheckSignAddress", 0)
	require.False(t, types.VerifySignature(cfg, block, block.Txs))
}
