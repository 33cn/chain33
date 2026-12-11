package types_test

import (
	"testing"

	"github.com/33cn/chain33/common"
	_ "github.com/33cn/chain33/system/address"
	_ "github.com/33cn/chain33/system/crypto/init"
	"github.com/33cn/chain33/system/crypto/sm2"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

func TestCheckSignAddress(t *testing.T) {
	pub := []byte{0x02, 0x01}
	require.NoError(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 0), Pubkey: pub}))
	require.NoError(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 1), Pubkey: pub}))
	require.NoError(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 2), Pubkey: pub}))
	require.ErrorIs(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 3), Pubkey: pub}), types.ErrSign)
	require.ErrorIs(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 4), Pubkey: pub}), types.ErrSign)
	require.NoError(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 0)}))
	require.ErrorIs(t, types.CheckSignAddress(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 2)}), types.ErrSign)
	require.NoError(t, types.CheckSignAddress(nil))
}

func TestCheckSignRecoversFromDriverPanic(t *testing.T) {
	// A 33-byte compressed key that is not a valid SM2 point makes the SM2 driver panic
	// inside tjfoc/gmsm. A modified Ty can point at that driver, so CheckSign must turn
	// the panic into a failed verification instead of crashing the node.
	pub, err := common.FromHex("02c2c6f31fddc282621ca4d47c6b342206b147f154512bb63ba39c7729a33762a5")
	require.NoError(t, err)
	sig, err := common.FromHex("30450221008ec3919beef3f55a0adc67da5a192960977afcc055a225778384e38ce25a7a750220115df4d999d65999a5c166c2c9530e561c313f7abd0588f03925bd39f92a91e8")
	require.NoError(t, err)
	sign := &types.Signature{Ty: types.EncodeSignID(sm2.ID, 0), Pubkey: pub, Signature: sig}
	require.NotPanics(t, func() {
		require.False(t, types.CheckSign([]byte("data"), "coins", sign, 1))
	})
}
