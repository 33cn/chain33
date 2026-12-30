package bipwallet

import (
	"encoding/hex"
	"testing"

	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/system/address/eth"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/assert"
)

var (
	mnem          = "叛 促 映 的 庆 站 袖 火 赋 仇 徙 酯 完 砖 乐 据 划 明 犯 谓 杂 模 卷 现"
	ed25519Pub    = "9039742b7dc5553ede2cb3bb61b73bdf5df3b21062b1df75109ba045766cb966"
	ed25519Addr   = "1Ptp353sEjjFa37UToFkeFRXSkNTXnxNM3"
	secp256k1Pub  = "03b2cb62dd207277abcda55523c467edba786db21106446e040fe2d3515053c8e5"
	secp256k1Addr = "17L828pQH9QGaZe1SfoRXqVau8BcyGJVgP"
	sm2Pub        = "03c4b4e32badcd3cb67bd43cf7d597e993ba2e4b5d121afbf22b4c5f7f064dea97"
	sm2Addr       = "1Nu3bt6GsoZb9szwP6oLm2yx5Dm9fK6mAp"
)

func TestNewMnemonicString(t *testing.T) {
	mne, err := NewMnemonicString(1, 128)
	assert.Nil(t, err)
	t.Log(mne)
	mne, err = NewMnemonicString(0, 128)
	assert.Nil(t, err)
	t.Log(mne)

	_, err = NewMnemonicString(0, 129)
	assert.NotNil(t, err)
}

func TestNewWalletFromMnemonic(t *testing.T) {
	_, err := NewWalletFromMnemonic(TypeYcc, types.ED25519, mnem+"test")
	assert.NotNil(t, err)
}

func TestEd25519PrivPub(t *testing.T) {
	wallet, err := NewWalletFromMnemonic(TypeYcc, types.ED25519, mnem)
	assert.Nil(t, err)
	priv, pub, err := wallet.NewKeyPair(0)
	assert.Nil(t, err)
	assert.Equal(t, len(priv), 64)
	assert.Equal(t, hex.EncodeToString(pub), ed25519Pub)

	//test address
	addr, err := PubToAddress(pub)
	assert.Nil(t, err)
	assert.Equal(t, addr, ed25519Addr)
	naddr, err := wallet.NewAddress(0)
	assert.Nil(t, err)
	assert.Equal(t, addr, naddr)
	tpub, err := PrivkeyToPub(TypeYcc, types.ED25519, priv)
	assert.Nil(t, err)
	assert.Equal(t, tpub, pub)
	_, err = PrivkeyToPub(TypeYcc+1, types.ED25519, priv)
	assert.NotNil(t, err)

}

func TestSecp256k1PrivPub(t *testing.T) {
	wallet, err := NewWalletFromMnemonic(TypeYcc, types.SECP256K1, mnem)
	assert.Nil(t, err)
	priv, pub, err := wallet.NewKeyPair(0)
	assert.Nil(t, err)
	assert.Equal(t, 32, len(priv))
	assert.Equal(t, hex.EncodeToString(pub), secp256k1Pub)

	//test address
	addr, err := PubToAddress(pub)
	assert.Nil(t, err)
	assert.Equal(t, addr, secp256k1Addr)
	naddr, err := wallet.NewAddress(0)
	assert.Nil(t, err)
	assert.Equal(t, addr, naddr)

	tpub, err := PrivkeyToPub(TypeYcc, types.SECP256K1, priv)
	assert.Nil(t, err)
	assert.Equal(t, tpub, pub)
}

func TestSm2PrivPub(t *testing.T) {
	wallet, err := NewWalletFromMnemonic(TypeYcc, types.SM2, mnem)
	assert.Nil(t, err)
	priv, pub, err := wallet.NewKeyPair(0)
	assert.Nil(t, err)
	assert.Equal(t, 32, len(priv))
	assert.Equal(t, sm2Pub, hex.EncodeToString(pub))

	//test address
	addr, err := PubToAddress(pub)
	assert.Nil(t, err)
	assert.Equal(t, sm2Addr, addr)
	naddr, err := wallet.NewAddress(0)
	assert.Nil(t, err)
	assert.Equal(t, addr, naddr)

	tpub, err := PrivkeyToPub(TypeYcc, types.SM2, priv)
	assert.Nil(t, err)
	assert.Equal(t, tpub, pub)
}

func TestGetSLIP0044CoinType(t *testing.T) {
	var coinNameType = map[string]uint32{
		"ETH": 0x8000003c,
		"BTC": 0x80000000,
		"AS":  0x80000382,
		"BTY": 0x80003333,
		"YCC": 0x80003334,
	}

	for k, v := range coinNameType {
		v1 := GetSLIP0044CoinType(k)
		assert.Equal(t, v, v1)
	}
}

// TestEthAddressFromMnemonicMatchesStandardWallet 使用标准钱包公开的测试向量
// (Hardhat 默认助记词、MetaMask 测试助记词) 校验 m/44'/60'/0'/0/index 的派生结果。
func TestEthAddressFromMnemonicMatchesStandardWallet(t *testing.T) {
	cases := []struct {
		name     string
		mnemonic string
		index    uint32
		priv     string
		addr     string
	}{
		{
			name:     "hardhat",
			mnemonic: "test test test test test test test test test test test junk",
			index:    0,
			priv:     "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80",
			addr:     "0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266",
		},
		{
			name:     "metamask",
			mnemonic: "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
			index:    0,
			priv:     "1ab42cc412b618bdea3a599e3c9bae199ebf030895b039e9db1e30dafb12b727",
			addr:     "0x9858effd232b4033e47d90003d41ec34ecaeda94",
		},
		{
			name:     "metamask-index1",
			mnemonic: "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
			index:    1,
			priv:     "9a983cb3d832fbde5ab49d692b7a8bf5b5d232479c99333d0fc8e1d21f1b55b6",
			addr:     "0x6fac4d18c912343bf86fa7049364dd4e424ab9c0",
		},
	}
	for _, c := range cases {
		wallet, err := NewWalletFromMnemonic(TypeEther, types.SECP256K1, c.mnemonic)
		assert.Nil(t, err, c.name)
		if err != nil {
			continue
		}
		priv, pub, err := wallet.NewKeyPair(c.index)
		assert.Nil(t, err, c.name)
		assert.Equal(t, c.priv, hex.EncodeToString(priv), c.name)
		assert.Equal(t, c.addr, address.PubKeyToAddr(eth.ID, pub), c.name)
	}
}
