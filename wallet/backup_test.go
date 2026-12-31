package wallet

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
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

// TestBackupRestorePreservesEthAddress is the other non-zero address type: restoring
// an ETH account must keep address id 2 instead of turning it into a legacy address.
func TestBackupRestorePreservesEthAddress(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w1, _, api1 := newPQTestWallet(t, cfg)
	require.NoError(t, w1.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api1)
	cr, err := crypto.Load("secp256k1", -1)
	require.NoError(t, err)
	key, err := cr.GenKey()
	require.NoError(t, err)
	imported, err := w1.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "eth-backup",
		AddressID: types.EthAddressID,
	})
	require.NoError(t, err)
	require.True(t, address.IsEthAddress(imported.Acc.Addr))

	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, w1.ProcDumpPrivkeysFile(backup, "backup-pass"))
	w2, _, api2 := newPQTestWallet(t, cfg)
	require.NoError(t, w2.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api2)
	require.NoError(t, w2.ProcImportPrivkeysFile(backup, "backup-pass"))
	_, err = w2.walletStore.GetAccountByAddr(imported.Acc.Addr)
	require.NoError(t, err)
	loaded, err := w2.getPrivKeyByAddr(imported.Acc.Addr)
	require.NoError(t, err)
	require.Equal(t, key.Bytes(), loaded.Bytes())
}

// legacyImportWalletBackup models the decrypt loop of the wallet version before the
// versioned backup header was introduced. It returns ErrVerifyOldpasswdFail when the
// first record cannot be decrypted; it used to silently skip a three-field record and
// report success, so a versioned file must not reach its field parser.
func legacyImportWalletBackup(content string, passwd string) error {
	for _, value := range strings.Split(content, "&ffzm.&**&") {
		decrypted, err := AesgcmDecrypter([]byte(passwd), []byte(value))
		if err != nil {
			return types.ErrVerifyOldpasswdFail
		}
		fields := strings.Split(string(decrypted), "& *.prickey.+.label.* &")
		if len(fields) != 2 {
			continue
		}
		return nil
	}
	return nil
}

// TestNewBackupFileRejectedByLegacyReader pins the compatibility direction that was
// broken: a new backup carries a version header so an old wallet fails on decryption
// instead of skipping its non-legacy records and returning success.
func TestNewBackupFileRejectedByLegacyReader(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api)

	key := pqTestKey(t)
	_, err := w.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "versioned-backup",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, w.ProcDumpPrivkeysFile(backup, "backup-pass"))
	content, err := os.ReadFile(backup)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(content), "C33-WALLET-BACKUP-V3\n"))

	require.ErrorIs(t, legacyImportWalletBackup(string(content), "backup-pass"), types.ErrVerifyOldpasswdFail,
		"a legacy wallet must fail instead of silently skipping the new backup")
}

// TestImportRejectsUnsupportedBackupVersion checks a future backup format returns an
// explicit error naming the format version needed, before trying to decrypt records.
func TestImportRejectsUnsupportedBackupVersion(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, _ := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, os.WriteFile(backup, []byte("C33-WALLET-BACKUP-V4\nfuture-record"), 0600))

	err := w.ProcImportPrivkeysFile(backup, "backup-pass")
	require.Error(t, err)
	require.ErrorContains(t, err, "wallet backup format version 4")
	require.ErrorContains(t, err, "newer than supported version 3")
	require.ErrorContains(t, err, "requires a wallet supporting backup format version 4 or newer")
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

func TestBackupRestorePreservesPQSignCount(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w1, _, api1 := newPQTestWallet(t, cfg)
	require.NoError(t, w1.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api1)

	key := pqTestKey(t)
	imported, err := w1.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "pq-usage-backup",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	addr := imported.Acc.Addr
	require.NoError(t, w1.walletStore.Set(CalcPQSignCountKey(addr), []byte("42")))

	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, w1.ProcDumpPrivkeysFile(backup, "backup-pass"))

	w2, _, api2 := newPQTestWallet(t, cfg)
	require.NoError(t, w2.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api2)
	require.NoError(t, w2.ProcImportPrivkeysFile(backup, "backup-pass"))

	usage, err := w2.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.Equal(t, uint64(42), usage.Count, "backup restore must keep the persisted PQ sign count")
	require.False(t, usage.RotationNeeded)
}

func TestLegacyPQBackupWithoutCountMarksUsageUnknown(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api)

	key := pqTestKey(t)
	content := hex.EncodeToString(key.Bytes()) + walletBackupFieldSeparator +
		"legacy-pq-backup" + walletBackupFieldSeparator + "5"
	encrypted, err := AesgcmEncrypter([]byte("backup-pass"), []byte(content))
	require.NoError(t, err)
	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, os.WriteFile(backup,
		[]byte("C33-WALLET-BACKUP-V2\n"+string(encrypted)), 0600))
	require.NoError(t, w.ProcImportPrivkeysFile(backup, "backup-pass"))

	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	usage, err := w.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.True(t, usage.RotationNeeded,
		"an old backup without a counter must not present the key as fresh")
}

func TestDirectPQImportMarksUsageUnknown(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))
	expectImportAccountCalls(api)

	key := pqTestKey(t)
	imported, err := w.ProcImportPrivKey(&types.ReqWalletImportPrivkey{
		Privkey:   hex.EncodeToString(key.Bytes()),
		Label:     "direct-pq-import",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	usage, err := w.GetPQSignUsage(imported.Acc.Addr)
	require.NoError(t, err)
	require.True(t, usage.RotationNeeded,
		"a directly imported PQ key has unknown prior signature usage")
}

func TestSeedRestorePQAccountMarksUsageUnknown(t *testing.T) {
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	expectImportAccountCalls(api)

	batch := w.walletStore.NewBatch(true)
	ok, err := SaveSeedInBatch(w.walletStore.GetDB(), mnemonic, w.Password, batch)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, batch.Write())

	acc, err := w.ProcCreateNewAccount(&types.ReqNewAccount{
		Label:     "restored-pq-account",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	usage, err := w.GetPQSignUsage(acc.Acc.Addr)
	require.NoError(t, err)
	require.True(t, usage.RotationNeeded,
		"a PQ account recreated from an externally supplied seed has unknown prior usage")
}

func TestLocallyGeneratedSeedPQAccountStartsFresh(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, api := newPQTestWallet(t, cfg)
	expectImportAccountCalls(api)

	seed, err := w.GenSeed(0)
	require.NoError(t, err)
	// Saving may happen in a later wallet process: the generated-seed marker
	// must survive a restart rather than live only in memory.
	restarted := &Wallet{
		walletStore: newStore(w.walletStore.GetDB()),
		Password:    w.Password,
		SignType:    w.SignType,
		CoinType:    w.CoinType,
	}
	ok, err := restarted.SaveSeed(restarted.Password, seed.Seed)
	require.NoError(t, err)
	require.True(t, ok)
	acc, err := w.ProcCreateNewAccount(&types.ReqNewAccount{
		Label:     "fresh-pq-account",
		AddressID: types.PQAddressID,
	})
	require.NoError(t, err)
	addr := acc.Acc.Addr
	checkUsage := func(wallet *Wallet, want uint64) {
		t.Helper()
		msg, err := wallet.On_GetPQSignUsage(&types.ReqString{Data: addr})
		require.NoError(t, err)
		usage := msg.(*types.ReplyPQSignUsage)
		require.Equal(t, want, usage.Count)
		require.False(t, usage.Unknown)
		require.False(t, usage.RotationNeeded)
		t.Logf("PQ signatures: %d, unknown: %t", usage.Count, usage.Unknown)
	}
	checkUsage(w, 0)
	api.On("GetProperFee", mock.Anything).Return(&types.ReplyProperFee{ProperFee: 100000}, nil)
	for nonce := int64(1); nonce <= 2; nonce++ {
		tx := &types.Transaction{Execer: []byte("coins"), Nonce: nonce, ChainID: cfg.GetChainID()}
		signedHex, err := w.ProcSignRawTx(&types.ReqSignRawTx{
			Addr: addr, TxHex: hex.EncodeToString(types.Encode(tx)), Expire: "0", AddressID: types.PQAddressID,
		})
		require.NoError(t, err)
		raw, err := common.FromHex(signedHex)
		require.NoError(t, err)
		var signed types.Transaction
		require.NoError(t, types.Decode(raw, &signed))
		require.Equal(t, types.EncodeSignID(types.PQCryptoID, types.PQAddressID), signed.Signature.Ty)
		require.Equal(t, addr, signed.From())
		require.True(t, signed.CheckSign(-1))
		checkUsage(w, uint64(nonce))
	}
	checkUsage(&Wallet{walletStore: newStore(w.walletStore.GetDB())}, 2)
}

func TestKnownBackupDoesNotDowngradeUnknownExistingPQUsage(t *testing.T) {
	cfg := types.NewChain33Config(types.GetDefaultCfgstring())
	w, _, _ := newPQTestWallet(t, cfg)
	require.NoError(t, w.walletStore.Set(wcom.CalcWalletSeed(), []byte("seed")))

	key := pqTestKey(t)
	addr := address.PubKeyToAddr(types.PQAddressID, key.PubKey().Bytes())
	encryptedKey := wcom.CBCEncrypterPrivkey([]byte(w.Password), key.Bytes())
	require.NoError(t, w.walletStore.SetWalletAccount(false, addr, &types.WalletAccountStore{
		Privkey: common.ToHex(encryptedKey),
		Addr:    addr,
		Label:   "existing-no-counter",
	}))
	_, err := w.walletStore.Get(CalcPQSignCountKey(addr))
	require.ErrorIs(t, err, types.ErrNotFound)

	content := hex.EncodeToString(key.Bytes()) + walletBackupFieldSeparator +
		"known-backup" + walletBackupFieldSeparator + "5" +
		walletBackupFieldSeparator + "5"
	encrypted, err := AesgcmEncrypter([]byte("backup-pass"), []byte(content))
	require.NoError(t, err)
	backup := filepath.Join(t.TempDir(), "privkeys")
	require.NoError(t, os.WriteFile(backup,
		[]byte("C33-WALLET-BACKUP-V3\n"+string(encrypted)), 0600))
	require.NoError(t, w.ProcImportPrivkeysFile(backup, "backup-pass"))

	usage, err := w.GetPQSignUsage(addr)
	require.NoError(t, err)
	require.True(t, usage.Unknown,
		"a backup count cannot erase unknown history of an existing key")
	require.True(t, usage.RotationNeeded)
}
