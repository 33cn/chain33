package types_test

import (
	"sync"
	"testing"

	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system/address"
	_ "github.com/33cn/chain33/system/crypto/init"
	"github.com/33cn/chain33/system/crypto/sm2"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

var registerHeightSignTypeOnce sync.Once

func TestCheckSignAddress(t *testing.T) {
	pub := []byte{0x02, 0x01}
	require.NoError(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 0), Pubkey: pub}, 1))
	require.NoError(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 1), Pubkey: pub}, 1))
	require.NoError(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 2), Pubkey: pub}, 1))
	require.ErrorIs(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 3), Pubkey: pub}, 1), types.ErrSign)
	require.ErrorIs(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 4), Pubkey: pub}, 1), types.ErrSign)
	require.NoError(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 0)}, 1))
	require.ErrorIs(t, types.CheckSignAddressAtHeight(&types.Signature{Ty: types.EncodeSignID(types.SECP256K1, 2)}, 1), types.ErrSign)
	require.NoError(t, types.CheckSignAddressAtHeight(nil, 1))
}

const testSignTyHeightCryptoID = 4001

// heightSignTyBinderCrypto accepts one canonical type of the height test driver.
type heightSignTyBinderCrypto struct{ signTyBinderCrypto }

func (heightSignTyBinderCrypto) ValidSignTy(ty int32) bool {
	return ty == types.EncodeSignID(testSignTyHeightCryptoID, 1)
}

// TestCheckSignAddressUsesBlockHeight verifies the sign type binder is selected at
// the requested height: before the driver's enable height there is no binder check,
// and from the enable height on the driver rejects a non-canonical signature type.
func TestCheckSignAddressUsesBlockHeight(t *testing.T) {
	const name = "testSignTyHeight"
	registerHeightSignTypeOnce.Do(func() {
		crypto.Register(name, heightSignTyBinderCrypto{}, crypto.WithRegOptionTypeID(testSignTyHeightCryptoID))
	})
	crypto.Init(&crypto.Config{EnableHeight: map[string]int64{name: 100}}, nil)

	canonical := &types.Signature{Ty: types.EncodeSignID(testSignTyHeightCryptoID, 1)}
	nonCanonical := &types.Signature{Ty: types.EncodeSignID(testSignTyHeightCryptoID, 0)}
	require.NoError(t, types.CheckSignAddressAtHeight(canonical, 99))
	require.NoError(t, types.CheckSignAddressAtHeight(canonical, 100))
	// Before activation the driver cannot be loaded, so the legacy path stays open.
	require.NoError(t, types.CheckSignAddressAtHeight(nonCanonical, 99))
	// From the activation height on, the binder rejects the relabeled type.
	require.ErrorIs(t, types.CheckSignAddressAtHeight(nonCanonical, 100), types.ErrSign)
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

// TestCheckSignRejectsLegacyCryptoOverPQAddress pins the reverse address-to-crypto
// binding: a legacy crypto driver must not borrow the pq-v2 address format, even
// though its own signature type check has no opinion about the address ID. The
// signature does not cover Ty, so without this check a secp256k1 or ed25519
// signature could be retyped to derive a pq-v2 address from the same public key.
func TestCheckSignRejectsLegacyCryptoOverPQAddress(t *testing.T) {
	for _, cryptoID := range []int32{types.SECP256K1, types.ED25519} {
		cr, err := crypto.Load(types.GetSignName("", int(cryptoID)), -1)
		require.NoError(t, err)
		priv, err := cr.GenKey()
		require.NoError(t, err)

		tx := &types.Transaction{
			Execer:  []byte("coins"),
			Payload: []byte("legacy crypto over pq address"),
			Fee:     1,
			Nonce:   1,
			ChainID: 1,
		}
		tx.Sign(types.EncodeSignID(cryptoID, types.PQAddressID), priv)
		require.ErrorIs(t, types.CheckSignAddressAtHeight(tx.GetSignature(), 1), types.ErrSign)
		require.False(t, tx.CheckSign(1), "crypto ID %d was accepted over a pq-v2 address", cryptoID)
	}
}
