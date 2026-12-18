package wallet

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/leansphincs"
	"github.com/33cn/chain33/types"
	wcom "github.com/33cn/chain33/wallet/common"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func expectImportAccountCalls(api *mocks.QueueProtocolAPI) {
	api.On("GetLastHeader").Return(&types.Header{StateHash: []byte("state")}, nil)
	api.On("StoreGet", mock.Anything).Return(&types.StoreReplyValue{Values: [][]byte{nil}}, nil)
}

// TestBackupRestorePreservesPQAddress checks a pq-v2 account restored from a backup
// keeps its address format and signing key instead of falling back to a legacy
// address derived from the same 32-byte seed.
func TestBackupRestorePreservesPQAddress(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w1, _, api1 := newPQTestWallet(t, cfg)
	require.NoError(t, w1.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api1)

	key := pqTestKey(t)
	imported, err := w1.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "pq-backup",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, w1.ProcDumpPrivkeysFile(backup, "backup-pass"))

	w2, _, api2 := newPQTestWallet(t, cfg)
	require.NoError(t, w2.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api2)
	require.NoError(t, w2.ProcImportPrivkeysFile(backup, "backup-pass"))

	_, err = w2.walletStore.GetAccountByAddr(imported.Acc.Addr)
	require.NoError(t, err, "restored account must use the original pq-v2 address")
	loaded, err := w2.getPrivKeyByAddr(imported.Acc.Addr)
	require.NoError(t, err)
	require.Equal(t, key.Bytes(), loaded.Bytes())
}

// TestImportLegacyPrivkeysFileFormat checks a backup written by the old two-field
// format still imports as the default address format with AddressID 0.
func TestImportLegacyPrivkeysFileFormat(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api)

	cr, err := crypto.Load("secp256k1", -1)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)
	content := hex.EncodeToString(key.Bytes()) + "& *.prickey.+.label.* &" + "legacy-backup"
	encrypted, err := AesgcmEncrypter([]byte("backup-pass"), []byte(content))
	require.NoError(t, err)
	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, os.WriteFile(backup, encrypted, 0600))

	require.NoError(t, w.ProcImportPrivkeysFile(backup, "backup-pass"))
	wantAddr := address.PubKeyToAddr(0, key.PubKey().Bytes())
	_, err = w.walletStore.GetAccountByAddr(wantAddr)
	require.NoError(t, err)
	loaded, err := w.getPrivKeyByAddr(wantAddr)
	require.NoError(t, err)
	require.Equal(t, key.Bytes(), loaded.Bytes())
}

// TestDumpPrivkeysFileReturnsErrorOnUnreadableAccount checks dump does not silently
// skip an account it cannot load and leave an incomplete backup behind.
func TestDumpPrivkeysFileReturnsErrorOnUnreadableAccount(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, _ := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))

	key := pqTestKey(t)
	otherSeed := make([]byte, len(key.Bytes()))
	otherSeed[0] = 0xff
	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	encrypted := wcom.CBCEncrypterPrivkey([]byte(w.Password), otherSeed)
	require.NoError(t, w.walletStore.SetWalletAccount(false, addr, &types.WalletAccountStore{
		Privkey: common.ToHex(encrypted),
		Addr:    addr,
		Label:   "bad-backup",
	}))

	backup := filepath.Join(t.TempDir(), "privkeys")
	require.ErrorIs(t, w.ProcDumpPrivkeysFile(backup, "backup-pass"), types.ErrInvalidAddress)
	_, err := os.Stat(backup)
	require.True(t, os.IsNotExist(err), "failed dump must not leave a partial backup file")
}

// TestDefaultDisabledWalletDumpReturnsError checks a wallet holding a PQ account while
// leanSPHINCS is not enabled reports an error from dump instead of silently skipping
// the account and returning success.
func TestDefaultDisabledWalletDumpReturnsError(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api)

	names, _ := crypto.GetCryptoList()
	withoutPQ := make([]string, 0, len(names))
	for _, name := range names {
		if name != "none" && name != leansphincs.Name {
			withoutPQ = append(withoutPQ, name)
		}
	}
	crypto.Init(&crypto.Config{EnableTypes: withoutPQ}, nil)
	t.Cleanup(func() {
		enable := make([]string, 0, len(names))
		for _, name := range names {
			if name != "none" {
				enable = append(enable, name)
			}
		}
		crypto.Init(&crypto.Config{EnableTypes: enable, EnableHeight: map[string]int64{leansphincs.Name: 0}}, nil)
	})

	key := pqTestKey(t)
	_, err := w.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "pq-disabled",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)

	backup := filepath.Join(t.TempDir(), "privkeys")
	require.Error(t, w.ProcDumpPrivkeysFile(backup, "backup-pass"))
	_, err = os.Stat(backup)
	require.True(t, os.IsNotExist(err), "failed dump must not leave a partial backup file")
}
