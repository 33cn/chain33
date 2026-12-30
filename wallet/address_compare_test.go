package wallet

import (
	"testing"

	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/types"
	wcom "github.com/33cn/chain33/wallet/common"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/stretchr/testify/require"
)

// TestGetPrivKeyByAddrAcceptsEIP55EthAddress checks a valid checksummed eth address
// reaches the same stored account as its lower-case form.
func TestGetPrivKeyByAddrAcceptsEIP55EthAddress(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, _ := newPQTestWallet(t, cfg)
	cr, err := crypto.Load("secp256k1", -1)
	require.NoError(t, err)

	var key crypto.PrivKey
	var lower, checksum string
	for {
		key, err = cr.GenKey()
		require.NoError(t, err)
		lower = address.PubKeyToAddr(types.EthAddressID, key.PubKey().Bytes())
		checksum = ethcommon.HexToAddress(lower).Hex()
		if checksum != lower {
			break
		}
	}

	encrypted := wcom.CBCEncrypterPrivkey([]byte(w.Password), key.Bytes())
	require.NoError(t, w.walletStore.SetWalletAccount(false, lower, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    lower,
		Label:   "eth-eip55",
	}))
	for _, addr := range []string{lower, checksum} {
		got, err := w.getPrivKeyByAddr(addr)
		require.NoError(t, err)
		require.Equal(t, key.Bytes(), got.Bytes())
	}
}
